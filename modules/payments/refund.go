package payments

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/events"
	"app/internal/module"
)

const (
	RefundModeProvider = "provider"
	RefundModeManual   = "manual"

	RefundPending   = "pending"
	RefundSucceeded = "succeeded"
	RefundFailed    = "failed"
)

// ErrRefundAmount means the amount is zero, negative or more than what is left.
var ErrRefundAmount = errors.New("payments: refund amount exceeds the remaining balance")

// Refund is money returned for a paid payment, through the channel's refund
// API or recorded by hand when the channel has none.
type Refund struct {
	ID          int64     `json:"id"`
	PaymentID   int64     `json:"payment_id"`
	Amount      int64     `json:"amount"`
	Currency    string    `json:"currency" db:",default"`
	Mode        string    `json:"mode"`
	Status      string    `json:"status" db:",default"`
	ProviderRef *string   `json:"provider_ref"`
	Reason      string    `json:"reason" db:",default"`
	Error       string    `json:"error" db:",default"`
	UserID      *int64    `json:"user_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Refund) TableName() string { return "payment_refunds" }

// Refunded is emitted after a refund is recorded. Payment carries the status
// after it: refunded once every unit has been returned.
type Refunded struct {
	Payment Payment
	Refund  Refund
}

// RefundInput asks the core to return money for a payment.
type RefundInput struct {
	PaymentID int64
	// Amount is in the payment's unit; zero refunds what is left.
	Amount int64
	Reason string
	// Manual records a refund settled outside the channel, without calling it.
	Manual bool
	UserID int64
}

// CanRefundThrough reports whether provider can return money itself.
func CanRefundThrough(provider string) bool {
	p := module.PaymentProviderNamed(provider)
	return p != nil && p.Refund != nil
}

// RefundedAmount is what has been returned (or is on its way) for payment.
func RefundedAmount(ctx context.Context, paymentID int64) (int64, error) {
	return db.Table("payment_refunds").
		WhereEq("payment_id", paymentID).
		WhereNe("status", RefundFailed).
		Sum[int64](ctx, "amount")
}

// RefundPayment returns money for a paid payment. A refund the provider
// rejects is kept as a failed row, so it never counts against the balance.
func RefundPayment(ctx context.Context, in RefundInput) (Refund, error) {
	payment, err := model.Find[Payment](ctx, in.PaymentID)
	if err != nil {
		return Refund{}, err
	}
	if payment.Status != StatusPaid {
		return Refund{}, fmt.Errorf("payments: cannot refund %s payment %d", payment.Status, payment.ID)
	}
	already, err := RefundedAmount(ctx, payment.ID)
	if err != nil {
		return Refund{}, err
	}
	remaining := payment.Amount - already
	amount := in.Amount
	if amount <= 0 {
		amount = remaining
	}
	if amount <= 0 || amount > remaining {
		return Refund{}, ErrRefundAmount
	}

	mode := RefundModeProvider
	var provider *module.PaymentProvider
	if in.Manual {
		mode = RefundModeManual
	} else {
		provider = module.PaymentProviderNamed(payment.Provider)
		if provider == nil || provider.Refund == nil {
			return Refund{}, fmt.Errorf("payments: provider %q has no refund API; record a manual refund", payment.Provider)
		}
		if provider.Enabled != nil && !provider.Enabled() {
			return Refund{}, fmt.Errorf("payments: provider %q is not configured", payment.Provider)
		}
	}

	refund := Refund{
		PaymentID: payment.ID,
		Amount:    amount,
		Currency:  payment.Currency,
		Mode:      mode,
		Status:    RefundPending,
		Reason:    strings.TrimSpace(in.Reason),
	}
	if in.UserID > 0 {
		refund.UserID = &in.UserID
	}
	if mode == RefundModeManual {
		refund.Status = RefundSucceeded
	}
	if err := model.Create(ctx, &refund); err != nil {
		return Refund{}, err
	}

	if provider != nil {
		ref := ""
		if payment.ProviderRef != nil {
			ref = *payment.ProviderRef
		}
		result, err := provider.Refund(ctx, module.PaymentRefund{
			PaymentID: payment.ID, RefundID: refund.ID, Provider: payment.Provider,
			ProviderRef: ref, Amount: amount, Currency: payment.Currency,
			Reason: refund.Reason, Metadata: decodeMeta(payment.Metadata),
		})
		if err != nil {
			_ = model.Update(ctx, &refund, db.Values{"status": RefundFailed, "error": err.Error()})
			return refund, err
		}
		vals := db.Values{"status": RefundSucceeded}
		if result.Status == "pending" {
			vals["status"] = RefundPending
		}
		if result.ProviderRef != "" {
			vals["provider_ref"] = result.ProviderRef
		}
		if err := model.Update(ctx, &refund, vals); err != nil {
			return refund, err
		}
		refund.Status = vals["status"].(string)
		if ref, ok := vals["provider_ref"].(string); ok {
			refund.ProviderRef = &ref
		}
	}

	if already+amount >= payment.Amount {
		if err := model.Update(ctx, &payment, db.Values{"status": StatusRefunded}); err != nil {
			return refund, err
		}
		payment.Status = StatusRefunded
	}
	events.Publish(ctx, Refunded{Payment: payment, Refund: refund})
	return refund, nil
}

// RefundsFor lists a payment's refunds, newest first.
func RefundsFor(ctx context.Context, paymentID int64) ([]Refund, error) {
	return model.Query[Refund]().Where("payment_id", "=", paymentID).OrderByDesc("id").Get(ctx)
}
