package payments

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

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
	if refund.Status != RefundPending {
		return refund, nil
	}

	vals := db.Values{}
	switch update.Status {
	case "refunded", RefundSucceeded:
		vals["status"] = RefundSucceeded
	case RefundFailed:
		vals["status"] = RefundFailed
		vals["error"] = strings.TrimSpace(update.Error)
	default:
		return Refund{}, fmt.Errorf("payments: unknown refund status %q", update.Status)
	}
	if err := model.Update(ctx, &refund, vals); err != nil {
		return Refund{}, err
	}
	refund.Status = vals["status"].(string)
	if msg, ok := vals["error"].(string); ok {
		refund.Error = msg
	}

	if payment, err = syncRefundedStatus(ctx, payment); err != nil {
		return refund, err
	}
	events.Publish(ctx, Refunded{Payment: payment, Refund: refund})
	return refund, nil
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
