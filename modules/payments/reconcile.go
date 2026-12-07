package payments

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/internal/module"
)

// ReconcileResult counts what one reconcile pass did.
type ReconcileResult struct {
	Checked int `json:"checked"`
	Updated int `json:"updated"`
	Failed  int `json:"failed"`
}

// ReconcilePending asks each channel about collects still pending after
// olderThan (a callback that never arrived) and applies a paid or failed answer
// through the same idempotent path as the callback.
func ReconcilePending(ctx context.Context, olderThan time.Duration, limit int) (ReconcileResult, error) {
	var result ReconcileResult
	if limit <= 0 {
		limit = 100
	}
	cutoff := date.Now(ctx).Add(-olderThan)
	rows, err := model.Query[Payment]().
		Where("status", "=", StatusPending).
		Where("created_at", "<=", cutoff).
		OrderBy("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return result, err
	}
	for _, payment := range rows {
		provider := module.PaymentProviderNamed(payment.Provider)
		if provider == nil || provider.Query == nil {
			continue
		}
		result.Checked++
		ref := ""
		if payment.ProviderRef != nil {
			ref = *payment.ProviderRef
		}
		answer, err := provider.Query(ctx, module.PaymentQuery{PaymentID: payment.ID, ProviderRef: ref})
		if err != nil {
			result.Failed++
			continue
		}
		if answer.Status != StatusPaid && answer.Status != StatusFailed {
			continue
		}
		update := module.PaymentUpdate{
			PaymentID: payment.ID, Provider: payment.Provider, ProviderRef: answer.ProviderRef,
			Status: answer.Status,
		}
		if answer.PaidAmount > 0 {
			update.Metadata = map[string]string{"paid_amount": fmt.Sprint(answer.PaidAmount)}
		}
		if _, err := ApplyUpdate(ctx, update); err != nil {
			result.Failed++
			continue
		}
		result.Updated++
	}
	return result, nil
}

// Statement returns the provider's own list of orders in a window, for
// channels that publish one.
func Statement(ctx context.Context, providerName string, req module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.Reconcile == nil {
		return nil, fmt.Errorf("payments: provider %q has no statement", providerName)
	}
	if provider.Enabled != nil && !provider.Enabled() {
		return nil, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	return provider.Reconcile(ctx, req)
}
