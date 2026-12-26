package payments

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/events"
	"app/internal/module"
)

// ApplyRefundUpdate settles a pending refund the channel reported through a
// callback, once. The refund is found by the provider_ref its Refund returned;
// a settled refund ignores later notices, and an amount that disagrees with
// the row is refused.
func ApplyRefundUpdate(ctx context.Context, update module.PaymentRefundUpdate) (Refund, error) {
	refund, payment, err := findRefundForUpdate(ctx, update)
	if err != nil {
		return Refund{}, err
	}
	if update.Amount > 0 && update.Amount != refund.Amount {
		return Refund{}, fmt.Errorf("payments: channel refunded %d for a %d refund", update.Amount, refund.Amount)
	}
	return settleRefund(ctx, payment, refund, update)
}

// settleRefund gives a pending refund the final status in update, once.
func settleRefund(ctx context.Context, payment Payment, refund Refund, update module.PaymentRefundUpdate) (Refund, error) {
	vals := db.Values{}
	switch update.Status {
	case "refunded", RefundSucceeded:
		vals["status"] = RefundSucceeded
		vals["hooks_due"] = true
		vals["error"] = ""
	case RefundFailed:
		vals["status"] = RefundFailed
		vals["error"] = strings.TrimSpace(update.Error)
	default:
		return Refund{}, fmt.Errorf("payments: unknown refund status %q", update.Status)
	}
	target := vals["status"].(string)
	if refund.Status == target {
		if target == RefundSucceeded {
			if err := runRefundedHooks(ctx, payment, refund); err != nil {
				return refund, err
			}
		}
		return refund, nil
	}
	if refund.Status != RefundPending {
		return Refund{}, fmt.Errorf("payments: refund %d settled as %s, cannot settle as %s", refund.ID, refund.Status, target)
	}
	vals["updated_at"] = date.Now(ctx)
	if update.ProviderRef != "" {
		vals["provider_ref"] = update.ProviderRef
	}

	n, err := db.Table("payment_refunds").
		WhereEq("id", refund.ID).
		WhereEq("status", RefundPending).
		Update(ctx, vals)
	if err != nil {
		return Refund{}, err
	}
	if n == 0 {
		refund, err := refundAfterCASMiss(ctx, refund.ID, target)
		if err != nil {
			return refund, err
		}
		if target == RefundSucceeded {
			payment, findErr := model.Find[Payment](ctx, refund.PaymentID)
			if findErr != nil {
				return refund, findErr
			}
			if err := runRefundedHooks(ctx, payment, refund); err != nil {
				return refund, err
			}
		}
		return refund, nil
	}
	refund.Status = target
	if update.ProviderRef != "" {
		refund.ProviderRef = &update.ProviderRef
	}
	if msg, ok := vals["error"].(string); ok {
		refund.Error = msg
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

func refundAfterCASMiss(ctx context.Context, id int64, target string) (Refund, error) {
	refund, err := model.Find[Refund](ctx, id)
	if err != nil {
		return Refund{}, err
	}
	if refund.Status == target {
		return refund, nil
	}
	return Refund{}, fmt.Errorf("payments: refund %d settled as %s, cannot settle as %s", id, refund.Status, target)
}

func findRefundForUpdate(ctx context.Context, update module.PaymentRefundUpdate) (Refund, Payment, error) {
	if update.ProviderRef == "" {
		return Refund{}, Payment{}, fmt.Errorf("payments: refund update needs a provider ref")
	}
	rows, err := model.Query[Refund]().Where("provider_ref", "=", update.ProviderRef).Get(ctx)
	if err != nil {
		return Refund{}, Payment{}, err
	}
	for _, refund := range rows {
		payment, err := model.Find[Payment](ctx, refund.PaymentID)
		if err != nil {
			if db.IsNotFound(err) {
				continue
			}
			return Refund{}, Payment{}, err
		}
		if update.Provider != "" && payment.Provider != update.Provider {
			continue
		}
		return refund, payment, nil
	}
	return Refund{}, Payment{}, fmt.Errorf("payments: no refund %q: %w", update.ProviderRef, sql.ErrNoRows)
}

// syncRefundedStatus moves a payment between paid and refunded to match what
// its refunds add up to: a rejected refund reopens a payment RefundPayment
// had already closed.
func syncRefundedStatus(ctx context.Context, payment Payment) (Payment, error) {
	if payment.Status != StatusPaid && payment.Status != StatusRefunded {
		return payment, nil
	}
	returned, err := RefundedAmount(ctx, payment.ID)
	if err != nil {
		return payment, err
	}
	status := StatusPaid
	if returned >= payment.Amount {
		status = StatusRefunded
	}
	if status == payment.Status {
		return payment, nil
	}
	if err := model.Update(ctx, &payment, db.Values{"status": status}); err != nil {
		return payment, err
	}
	payment.Status = status
	return payment, nil
}
