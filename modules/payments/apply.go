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
		if update.ProviderRef != "" && payment.ProviderRef != nil && *payment.ProviderRef != "" && *payment.ProviderRef != update.ProviderRef {
			return Payment{}, fmt.Errorf("payments: provider reference mismatch for payment %d", payment.ID)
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
	if update.PaidAmount == 0 && !catalogPriced(payment.Provider) {
		return Payment{}, fmt.Errorf("payments: paid notice for payment %d carries no amount", payment.ID)
	}
	if update.PaidAmount > 0 && update.PaidAmount != payment.Amount {
		return Payment{}, fmt.Errorf("payments: provider paid %d for payment %d amount %d", update.PaidAmount, payment.ID, payment.Amount)
	}
	if payment.Status == StatusPaid {
		// Side effects may have failed after settle; hooks are idempotent.
		if err := runPaidHooks(ctx, payment); err != nil {
			return payment, err
		}
		return payment, nil
	}
	if payment.Status != StatusPending {
		return Payment{}, fmt.Errorf("payments: cannot pay %s payment %d", payment.Status, payment.ID)
	}
	now := date.Now(ctx)
	vals := db.Values{
		"status":     StatusPaid,
		"paid_at":    now,
		"hooks_due":  true,
		"updated_at": now,
	}
	if update.ProviderRef != "" && (payment.ProviderRef == nil || *payment.ProviderRef == "") {
		vals["provider_ref"] = update.ProviderRef
	}
	if meta := mergeMeta(payment.Metadata, update.Metadata); meta != payment.Metadata {
		vals["metadata"] = meta
	}
	n, err := db.Table("payments").
		WhereEq("id", payment.ID).
		WhereEq("status", StatusPending).
		Update(ctx, vals)
	if err != nil {
		return Payment{}, err
	}
	if n == 0 {
		payment, err := paymentAfterCASMiss(ctx, payment.ID, StatusPaid)
		if err != nil {
			return payment, err
		}
		if err := runPaidHooks(ctx, payment); err != nil {
			return payment, err
		}
		return payment, nil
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
	if err := runPaidHooks(ctx, payment); err != nil {
		return payment, err
	}
	return payment, nil
}

func markFailed(ctx context.Context, payment Payment, update module.PaymentUpdate) (Payment, error) {
	if payment.Status == StatusFailed {
		if err := runFailedHooks(ctx, payment); err != nil {
			return payment, err
		}
		return payment, nil
	}
	if payment.Status != StatusPending {
		return Payment{}, fmt.Errorf("payments: cannot fail %s payment %d", payment.Status, payment.ID)
	}
	now := date.Now(ctx)
	vals := db.Values{"status": StatusFailed, "hooks_due": true, "updated_at": now}
	if meta := mergeMeta(payment.Metadata, update.Metadata); meta != payment.Metadata {
		vals["metadata"] = meta
	}
	n, err := db.Table("payments").
		WhereEq("id", payment.ID).
		WhereEq("status", StatusPending).
		Update(ctx, vals)
	if err != nil {
		return Payment{}, err
	}
	if n == 0 {
		payment, err := paymentAfterCASMiss(ctx, payment.ID, StatusFailed)
		if err != nil {
			return payment, err
		}
		if err := runFailedHooks(ctx, payment); err != nil {
			return payment, err
		}
		return payment, nil
	}
	payment.Status = StatusFailed
	if meta, ok := vals["metadata"].(string); ok {
		payment.Metadata = meta
	}
	events.Publish(ctx, Failed{Payment: payment})
	if err := runFailedHooks(ctx, payment); err != nil {
		return payment, err
	}
	return payment, nil
}

func paymentAfterCASMiss(ctx context.Context, id int64, target string) (Payment, error) {
	payment, err := model.Find[Payment](ctx, id)
	if err != nil {
		return Payment{}, err
	}
	if payment.Status == target {
		return payment, nil
	}
	return Payment{}, fmt.Errorf("payments: payment %d settled as %s, cannot settle as %s", id, payment.Status, target)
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

// catalogPriced reports whether the named provider charges its own catalog
// prices, so a paid notice from it may come without an amount.
func catalogPriced(provider string) bool {
	p := module.PaymentProviderNamed(provider)
	return p != nil && p.CatalogPriced
}
