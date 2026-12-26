package payments

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	HooksDue    bool      `json:"-" db:",default"` // see hooks.go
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
		WhereIn("status", []string{RefundPending, RefundSucceeded}).
		Sum[int64](ctx, "amount")
}

// RefundPayment returns money for a paid payment. A refund the provider
// rejects is kept as a failed row, so it never counts against the balance. One
// without an answer comes back pending with Error set, and ReconcileRefunds
// sends it again.
func RefundPayment(ctx context.Context, in RefundInput) (Refund, error) {
	reservation, err := db.TransactionValue(ctx, func(tx context.Context) (refundReservation, error) {
		return reserveRefund(tx, in)
	})
	if err != nil {
		return Refund{}, err
	}
	payment := reservation.Payment
	refund := reservation.Refund
	if reservation.Provider != nil {
		result, err := sendRefund(ctx, reservation.Provider, payment, refund)
		if errors.Is(err, module.ErrRefused) {
			updateErr := model.Update(ctx, &refund, db.Values{"status": RefundFailed, "error": err.Error()})
			refund.Status = RefundFailed
			refund.Error = err.Error()
			_, syncErr := syncRefundedStatus(ctx, payment)
			return refund, errors.Join(err, updateErr, syncErr)
		}
		vals := db.Values{"status": RefundSucceeded}
		if err != nil || result.Status == RefundPending {
			vals["status"] = RefundPending
		}
		vals["hooks_due"] = vals["status"] == RefundSucceeded
		if err != nil {
			slog.WarnContext(ctx, "Refund outcome unknown; it will be sent again.", "refund", refund.ID, "provider", payment.Provider, "error", err)
			vals["error"] = err.Error()
		}
		if result.ProviderRef != "" {
			vals["provider_ref"] = result.ProviderRef
		}
		if err := model.Update(ctx, &refund, vals); err != nil {
			return refund, err
		}
		refund.Status = vals["status"].(string)
		if msg, ok := vals["error"].(string); ok {
			refund.Error = msg
		}
		if ref, ok := vals["provider_ref"].(string); ok {
			refund.ProviderRef = &ref
		}
	}

	payment, err = syncRefundedStatus(ctx, payment)
	if err != nil {
		return refund, err
	}
	events.Publish(ctx, Refunded{Payment: payment, Refund: refund})
	if err := runRefundedHooks(ctx, payment, refund); err != nil {
		return refund, err
	}
	return refund, nil
}

// sendRefund asks the channel for refund; sending one again is safe.
func sendRefund(ctx context.Context, provider *module.PaymentProvider, payment Payment, refund Refund) (module.PaymentRefundResult, error) {
	ref := ""
	if payment.ProviderRef != nil {
		ref = *payment.ProviderRef
	}
	result, err := provider.Refund(ctx, module.PaymentRefund{
		PaymentID: payment.ID, RefundID: refund.ID, Provider: payment.Provider,
		ProviderRef: ref, Amount: refund.Amount, Currency: payment.Currency,
		Reason: refund.Reason, Metadata: decodeMeta(payment.Metadata),
	})
	if err == nil && result.Status == RefundFailed {
		err = fmt.Errorf("payments: %w: refund %s", module.ErrRefused, result.ProviderRef)
	}
	return result, err
}

type refundReservation struct {
	Payment  Payment
	Refund   Refund
	Provider *module.PaymentProvider
}

func reserveRefund(ctx context.Context, in RefundInput) (refundReservation, error) {
	payment, err := model.Query[Payment]().LockForUpdate().Find(ctx, in.PaymentID)
	if err != nil {
		return refundReservation{}, err
	}
	amount, err := refundAmount(ctx, payment, in.Amount)
	if err != nil {
		return refundReservation{}, err
	}

	mode := RefundModeProvider
	var provider *module.PaymentProvider
	if in.Manual {
		mode = RefundModeManual
	} else {
		provider = module.PaymentProviderNamed(payment.Provider)
		if provider == nil || provider.Refund == nil {
			return refundReservation{}, fmt.Errorf("payments: provider %q has no refund API; record a manual refund", payment.Provider)
		}
		if !Enabled(ctx, payment.Provider) {
			return refundReservation{}, fmt.Errorf("payments: provider %q is not configured", payment.Provider)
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
		refund.Status, refund.HooksDue = RefundSucceeded, true
	}
	if err := model.Create(ctx, &refund); err != nil {
		return refundReservation{}, err
	}
	return refundReservation{Payment: payment, Refund: refund, Provider: provider}, nil
}

// refundAmount is what refunding asked of payment returns: zero is all that is
// left.
func refundAmount(ctx context.Context, payment Payment, asked int64) (int64, error) {
	if payment.Status != StatusPaid {
		return 0, fmt.Errorf("payments: cannot refund %s payment %d", payment.Status, payment.ID)
	}
	already, err := RefundedAmount(ctx, payment.ID)
	if err != nil {
		return 0, err
	}
	remaining := payment.Amount - already
	if asked <= 0 {
		asked = remaining
	}
	if asked <= 0 || asked > remaining {
		return 0, ErrRefundAmount
	}
	return asked, nil
}

// RefundsFor lists a payment's refunds, newest first.
func RefundsFor(ctx context.Context, paymentID int64) ([]Refund, error) {
	return model.Query[Refund]().Where("payment_id", "=", paymentID).OrderByDesc("id").Get(ctx)
}
