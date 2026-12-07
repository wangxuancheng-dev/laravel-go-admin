package payments

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/events"
	"app/internal/module"
)

// ApplyPayoutUpdate marks a payout succeed or failed once.
func ApplyPayoutUpdate(ctx context.Context, update module.PaymentUpdate) (Payout, error) {
	payout, err := findPayoutForUpdate(ctx, update)
	if err != nil {
		return Payout{}, err
	}
	switch strings.ToLower(update.Status) {
	case PayoutSucceed, StatusPaid, "success":
		return markPayoutSucceed(ctx, payout, update)
	case PayoutFailed:
		return markPayoutFailed(ctx, payout, update)
	default:
		return Payout{}, fmt.Errorf("payments: unknown payout status %q", update.Status)
	}
}

func findPayoutForUpdate(ctx context.Context, update module.PaymentUpdate) (Payout, error) {
	if update.PaymentID > 0 {
		payout, err := model.Find[Payout](ctx, update.PaymentID)
		if err != nil {
			return Payout{}, err
		}
		if update.Provider != "" && payout.Provider != "" && payout.Provider != update.Provider {
			return Payout{}, fmt.Errorf("payments: provider mismatch for payout %d", payout.ID)
		}
		return payout, nil
	}
	if update.ProviderRef == "" {
		return Payout{}, fmt.Errorf("payments: payout update needs id or provider ref")
	}
	q := model.Query[Payout]().Where("provider_ref", "=", update.ProviderRef)
	if update.Provider != "" {
		q = q.Where("provider", "=", update.Provider)
	}
	return q.First(ctx)
}

func markPayoutSucceed(ctx context.Context, payout Payout, update module.PaymentUpdate) (Payout, error) {
	if payout.Status == PayoutSucceed {
		return payout, nil
	}
	if payout.Status != PayoutPending && payout.Status != PayoutProcessing {
		return Payout{}, fmt.Errorf("payments: cannot succeed %s payout %d", payout.Status, payout.ID)
	}
	now := date.Now(ctx)
	vals := db.Values{"status": PayoutSucceed, "finished_at": now}
	if update.ProviderRef != "" && (payout.ProviderRef == nil || *payout.ProviderRef == "") {
		vals["provider_ref"] = update.ProviderRef
	}
	if meta := mergeMeta(payout.Metadata, update.Metadata); meta != payout.Metadata {
		vals["metadata"] = meta
	}
	if err := model.Update(ctx, &payout, vals); err != nil {
		return Payout{}, err
	}
	payout.Status = PayoutSucceed
	payout.FinishedAt = &now
	events.Publish(ctx, PayoutSucceedEvent{Payout: payout})
	return payout, nil
}

func markPayoutFailed(ctx context.Context, payout Payout, update module.PaymentUpdate) (Payout, error) {
	if payout.Status == PayoutFailed {
		return payout, nil
	}
	if payout.Status != PayoutPending && payout.Status != PayoutProcessing {
		return Payout{}, fmt.Errorf("payments: cannot fail %s payout %d", payout.Status, payout.ID)
	}
	now := date.Now(ctx)
	vals := db.Values{"status": PayoutFailed, "finished_at": now}
	if meta := mergeMeta(payout.Metadata, update.Metadata); meta != payout.Metadata {
		vals["metadata"] = meta
	}
	if err := model.Update(ctx, &payout, vals); err != nil {
		return Payout{}, err
	}
	payout.Status = PayoutFailed
	payout.FinishedAt = &now
	events.Publish(ctx, PayoutFailedEvent{Payout: payout})
	return payout, nil
}
