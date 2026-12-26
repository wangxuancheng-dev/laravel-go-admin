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
		if update.ProviderRef != "" && payout.ProviderRef != nil && *payout.ProviderRef != "" && *payout.ProviderRef != update.ProviderRef {
			return Payout{}, fmt.Errorf("payments: provider reference mismatch for payout %d", payout.ID)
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
		if err := runPayoutSucceedHooks(ctx, payout); err != nil {
			return payout, err
		}
		return payout, nil
	}
	if payout.Status != PayoutPending && payout.Status != PayoutProcessing {
		return Payout{}, fmt.Errorf("payments: cannot succeed %s payout %d", payout.Status, payout.ID)
	}
	now := date.Now(ctx)
	vals := db.Values{"status": PayoutSucceed, "finished_at": now, "hooks_due": true, "updated_at": now}
	if update.ProviderRef != "" && (payout.ProviderRef == nil || *payout.ProviderRef == "") {
		vals["provider_ref"] = update.ProviderRef
	}
	if meta := mergeMeta(payout.Metadata, update.Metadata); meta != payout.Metadata {
		vals["metadata"] = meta
	}
	n, err := db.Table("payouts").
		WhereEq("id", payout.ID).
		WhereEq("status", payout.Status).
		Update(ctx, vals)
	if err != nil {
		return Payout{}, err
	}
	if n == 0 {
		payout, err := payoutAfterCASMiss(ctx, payout.ID, PayoutSucceed)
		if err != nil {
			return payout, err
		}
		if err := runPayoutSucceedHooks(ctx, payout); err != nil {
			return payout, err
		}
		return payout, nil
	}
	payout.Status = PayoutSucceed
	payout.FinishedAt = &now
	if ref, ok := vals["provider_ref"].(string); ok {
		payout.ProviderRef = &ref
	}
	if meta, ok := vals["metadata"].(string); ok {
		payout.Metadata = meta
	}
	events.Publish(ctx, PayoutSucceedEvent{Payout: payout})
	if err := runPayoutSucceedHooks(ctx, payout); err != nil {
		return payout, err
	}
	return payout, nil
}

func markPayoutFailed(ctx context.Context, payout Payout, update module.PaymentUpdate) (Payout, error) {
	if payout.Status == PayoutFailed {
		if err := runPayoutFailedHooks(ctx, payout); err != nil {
			return payout, err
		}
		return payout, nil
	}
	if payout.Status != PayoutPending && payout.Status != PayoutProcessing {
		return Payout{}, fmt.Errorf("payments: cannot fail %s payout %d", payout.Status, payout.ID)
	}
	now := date.Now(ctx)
	vals := db.Values{"status": PayoutFailed, "finished_at": now, "hooks_due": true, "updated_at": now}
	if meta := mergeMeta(payout.Metadata, update.Metadata); meta != payout.Metadata {
		vals["metadata"] = meta
	}
	n, err := db.Table("payouts").
		WhereEq("id", payout.ID).
		WhereEq("status", payout.Status).
		Update(ctx, vals)
	if err != nil {
		return Payout{}, err
	}
	if n == 0 {
		payout, err := payoutAfterCASMiss(ctx, payout.ID, PayoutFailed)
		if err != nil {
			return payout, err
		}
		if err := runPayoutFailedHooks(ctx, payout); err != nil {
			return payout, err
		}
		return payout, nil
	}
	payout.Status = PayoutFailed
	payout.FinishedAt = &now
	if meta, ok := vals["metadata"].(string); ok {
		payout.Metadata = meta
	}
	events.Publish(ctx, PayoutFailedEvent{Payout: payout})
	if err := runPayoutFailedHooks(ctx, payout); err != nil {
		return payout, err
	}
	return payout, nil
}

func payoutAfterCASMiss(ctx context.Context, id int64, target string) (Payout, error) {
	payout, err := model.Find[Payout](ctx, id)
	if err != nil {
		return Payout{}, err
	}
	if payout.Status == target {
		return payout, nil
	}
	return Payout{}, fmt.Errorf("payments: payout %d settled as %s, cannot settle as %s", id, payout.Status, target)
}
