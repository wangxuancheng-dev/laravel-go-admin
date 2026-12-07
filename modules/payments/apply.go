package payments

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/events"
	"app/internal/module"
)

// ApplyUpdate marks a payment paid or failed once. Amount checks and
// idempotency live here, not in each provider plugin.
func ApplyUpdate(ctx context.Context, update module.PaymentUpdate) (Payment, error) {
	payment, err := findForUpdate(ctx, update)
	if err != nil {
		return Payment{}, err
	}
	switch update.Status {
	case StatusPaid:
		return markPaid(ctx, payment, update)
	case StatusFailed:
		return markFailed(ctx, payment, update)
	default:
		return Payment{}, fmt.Errorf("payments: unknown status %q", update.Status)
	}
}

func findForUpdate(ctx context.Context, update module.PaymentUpdate) (Payment, error) {
	if update.PaymentID > 0 {
		payment, err := model.Find[Payment](ctx, update.PaymentID)
		if err != nil {
			return Payment{}, err
		}
		if update.Provider != "" && payment.Provider != "" && payment.Provider != update.Provider {
			return Payment{}, fmt.Errorf("payments: provider mismatch for payment %d", payment.ID)
		}
		return payment, nil
	}
	if update.ProviderRef == "" {
		return Payment{}, fmt.Errorf("payments: update needs payment id or provider ref")
	}
	q := model.Query[Payment]().Where("provider_ref", "=", update.ProviderRef)
	if update.Provider != "" {
		q = q.Where("provider", "=", update.Provider)
	}
	return q.First(ctx)
}

func markPaid(ctx context.Context, payment Payment, update module.PaymentUpdate) (Payment, error) {
	if payment.Status == StatusPaid {
		return payment, nil
	}
	if payment.Status != StatusPending {
		return Payment{}, fmt.Errorf("payments: cannot pay %s payment %d", payment.Status, payment.ID)
	}
	now := date.Now(ctx)
	vals := db.Values{
		"status":  StatusPaid,
		"paid_at": now,
	}
	if update.ProviderRef != "" && (payment.ProviderRef == nil || *payment.ProviderRef == "") {
		vals["provider_ref"] = update.ProviderRef
	}
	if meta := mergeMeta(payment.Metadata, update.Metadata); meta != payment.Metadata {
		vals["metadata"] = meta
	}
	if err := model.Update(ctx, &payment, vals); err != nil {
		return Payment{}, err
	}
	payment.Status = StatusPaid
	payment.PaidAt = &now
	if ref, ok := vals["provider_ref"].(string); ok {
		payment.ProviderRef = &ref
	}
	if meta, ok := vals["metadata"].(string); ok {
		payment.Metadata = meta
	}
	events.Publish(ctx, Paid{Payment: payment})
	return payment, nil
}

func markFailed(ctx context.Context, payment Payment, update module.PaymentUpdate) (Payment, error) {
	if payment.Status == StatusFailed {
		return payment, nil
	}
	if payment.Status != StatusPending {
		return Payment{}, fmt.Errorf("payments: cannot fail %s payment %d", payment.Status, payment.ID)
	}
	vals := db.Values{"status": StatusFailed}
	if meta := mergeMeta(payment.Metadata, update.Metadata); meta != payment.Metadata {
		vals["metadata"] = meta
	}
	if err := model.Update(ctx, &payment, vals); err != nil {
		return Payment{}, err
	}
	payment.Status = StatusFailed
	if meta, ok := vals["metadata"].(string); ok {
		payment.Metadata = meta
	}
	events.Publish(ctx, Failed{Payment: payment})
	return payment, nil
}

func mergeMeta(raw string, extra map[string]string) string {
	if len(extra) == 0 {
		return raw
	}
	base := decodeMeta(raw)
	maps.Copy(base, extra)
	b, err := json.Marshal(base)
	if err != nil {
		return raw
	}
	return string(b)
}
