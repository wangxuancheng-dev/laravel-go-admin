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

// CreateInput is what a consumer passes to start a charge through the core.
type CreateInput struct {
	Provider       string
	Source         string
	SourceID       string
	Amount         int64
	AmountScale    int64
	Currency       string
	IdempotencyKey string
	Metadata       map[string]string
	SuccessURL     string
	CancelURL      string
	CustomerID     string
	Params         map[string]string
}

// Create inserts a pending payment, asks the provider to start checkout, and
// stores the provider reference. Reusing IdempotencyKey returns the existing
// row and starts checkout again only while it is still pending.
func Create(ctx context.Context, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	provider := module.PaymentProviderNamed(in.Provider)
	if provider == nil || provider.Checkout == nil {
		return Payment{}, module.PaymentCheckoutResult{}, fmt.Errorf("payments: unknown provider %q", in.Provider)
	}
	if provider.Enabled != nil && !provider.Enabled() {
		return Payment{}, module.PaymentCheckoutResult{}, fmt.Errorf("payments: provider %q is not configured", in.Provider)
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return Payment{}, module.PaymentCheckoutResult{}, fmt.Errorf("payments: idempotency key required")
	}
	if in.Amount < 0 {
		return Payment{}, module.PaymentCheckoutResult{}, fmt.Errorf("payments: amount must be >= 0")
	}
	if in.AmountScale <= 0 {
		in.AmountScale = DefaultAmountScale(in.Provider)
	}

	meta, err := json.Marshal(in.Metadata)
	if err != nil {
		return Payment{}, module.PaymentCheckoutResult{}, err
	}
	if meta == nil {
		meta = []byte("{}")
	}

	existing, err := model.Query[Payment]().Where("idempotency_key", "=", in.IdempotencyKey).First(ctx)
	if err == nil {
		if existing.Status != StatusPending {
			return existing, module.PaymentCheckoutResult{}, fmt.Errorf("payments: idempotency key already finished")
		}
		return checkoutPending(ctx, provider, existing, in)
	}
	if !db.IsNotFound(err) {
		return Payment{}, module.PaymentCheckoutResult{}, err
	}

	payment := Payment{
		Provider:       in.Provider,
		Status:         StatusPending,
		Source:         in.Source,
		SourceID:       in.SourceID,
		Amount:         in.Amount,
		AmountScale:    in.AmountScale,
		Currency:       normalizeCurrency(in.Currency),
		Metadata:       string(meta),
		IdempotencyKey: in.IdempotencyKey,
	}
	if err := model.Create(ctx, &payment); err != nil {
		return Payment{}, module.PaymentCheckoutResult{}, err
	}
	return checkoutPending(ctx, provider, payment, in)
}

func checkoutPending(ctx context.Context, provider *module.PaymentProvider, payment Payment, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	meta := decodeMeta(payment.Metadata)
	for k, v := range in.Metadata {
		meta[k] = v
	}
	result, err := provider.Checkout(ctx, module.PaymentCheckout{
		ID:         payment.ID,
		Provider:   payment.Provider,
		Source:     payment.Source,
		SourceID:   payment.SourceID,
		Amount:     payment.Amount,
		Currency:   payment.Currency,
		Metadata:   meta,
		SuccessURL: in.SuccessURL,
		CancelURL:  in.CancelURL,
		CustomerID: in.CustomerID,
		Params:     in.Params,
	})
	if err != nil {
		return payment, module.PaymentCheckoutResult{}, err
	}
	if result.ProviderRef != "" {
		ref := result.ProviderRef
		if err := model.Update(ctx, &payment, db.Values{"provider_ref": ref}); err != nil {
			return payment, module.PaymentCheckoutResult{}, err
		}
		payment.ProviderRef = &ref
	}
	return payment, result, nil
}

func decodeMeta(raw string) map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		return map[string]string{}
	}
	return out
}
