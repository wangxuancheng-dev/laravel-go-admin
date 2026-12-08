package payments

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
)

// PayoutInput is what a consumer passes to start a disbursement.
type PayoutInput struct {
	Provider       string
	Source         string
	SourceID       string
	Amount         int64
	AmountScale    int64
	Currency       string
	IdempotencyKey string
	Metadata       map[string]string
	CallbackURL    string
	Params         map[string]string
	// AfterInsert runs after the pending payout row exists and before the
	// provider is called, so callers can attach the id (wallet withdrawals)
	// before money moves on the channel.
	AfterInsert func(context.Context, Payout) error
}

// CreatePayout inserts a pending payout, asks the provider to create it, and
// stores the provider reference.
func CreatePayout(ctx context.Context, in PayoutInput) (Payout, module.PaymentPayoutResult, error) {
	provider := module.PaymentProviderNamed(in.Provider)
	if provider == nil || provider.Payout == nil {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: provider %q has no payout", in.Provider)
	}
	if provider.Enabled != nil && !provider.Enabled() {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: provider %q is not configured", in.Provider)
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: idempotency key required")
	}
	if in.Amount <= 0 {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: payout amount must be > 0")
	}
	if in.AmountScale <= 0 {
		in.AmountScale = DefaultAmountScale(in.Provider)
	}

	meta, err := json.Marshal(in.Metadata)
	if err != nil {
		return Payout{}, module.PaymentPayoutResult{}, err
	}
	if meta == nil {
		meta = []byte("{}")
	}

	existing, err := model.Query[Payout]().Where("idempotency_key", "=", in.IdempotencyKey).First(ctx)
	if err == nil {
		if existing.Status != PayoutPending && existing.Status != PayoutProcessing {
			return existing, module.PaymentPayoutResult{}, fmt.Errorf("payments: idempotency key already finished")
		}
		if in.AfterInsert != nil {
			if err := in.AfterInsert(ctx, existing); err != nil {
				return existing, module.PaymentPayoutResult{}, err
			}
		}
		return payoutPending(ctx, provider, existing, in)
	}
	if !db.IsNotFound(err) {
		return Payout{}, module.PaymentPayoutResult{}, err
	}

	payout := Payout{
		Provider:       in.Provider,
		Status:         PayoutPending,
		Source:         in.Source,
		SourceID:       in.SourceID,
		Amount:         in.Amount,
		AmountScale:    in.AmountScale,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
		Metadata:       string(meta),
		IdempotencyKey: in.IdempotencyKey,
	}
	if err := model.Create(ctx, &payout); err != nil {
		return Payout{}, module.PaymentPayoutResult{}, err
	}
	if in.AfterInsert != nil {
		if err := in.AfterInsert(ctx, payout); err != nil {
			return payout, module.PaymentPayoutResult{}, err
		}
	}
	return payoutPending(ctx, provider, payout, in)
}

func payoutPending(ctx context.Context, provider *module.PaymentProvider, payout Payout, in PayoutInput) (Payout, module.PaymentPayoutResult, error) {
	meta := decodeMeta(payout.Metadata)
	for k, v := range in.Metadata {
		meta[k] = v
	}
	result, err := provider.Payout(ctx, module.PaymentPayout{
		ID:          payout.ID,
		Provider:    payout.Provider,
		Source:      payout.Source,
		SourceID:    payout.SourceID,
		Amount:      payout.Amount,
		Currency:    payout.Currency,
		Metadata:    meta,
		CallbackURL: in.CallbackURL,
		Params:      in.Params,
	})
	if err != nil {
		return payout, module.PaymentPayoutResult{}, err
	}
	vals := db.Values{"status": PayoutProcessing}
	if result.ProviderRef != "" {
		vals["provider_ref"] = result.ProviderRef
	}
	if err := model.Update(ctx, &payout, vals); err != nil {
		return payout, module.PaymentPayoutResult{}, err
	}
	payout.Status = PayoutProcessing
	if result.ProviderRef != "" {
		ref := result.ProviderRef
		payout.ProviderRef = &ref
	}
	return payout, result, nil
}
