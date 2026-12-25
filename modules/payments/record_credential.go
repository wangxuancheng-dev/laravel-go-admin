package payments

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
)

// ProviderParamsForRecord resolves credential-driven params from a payment or
// payout metadata that stores product_id (+ optional product_source).
// Nil map means no product binding (e.g. Stripe subscription billing).
func ProviderParamsForRecord(ctx context.Context, provider, metadata string) (map[string]string, error) {
	meta := decodeMeta(metadata)
	pid, _ := strconv.ParseInt(strings.TrimSpace(meta["product_id"]), 10, 64)
	if pid <= 0 {
		return nil, nil
	}
	loadCtx := ctx
	if meta["product_source"] == CollectSourcePlatform {
		loadCtx = tenancy.Platform(ctx)
	}
	product, _, cfg, err := loadAnyProduct(loadCtx, pid)
	if err != nil {
		return nil, err
	}
	if provider != "" && product.Provider != "" && !strings.EqualFold(product.Provider, provider) {
		return nil, fmt.Errorf("payments: product provider mismatch")
	}
	return ProviderParams(product.Provider, cfg, DecodeParams(product.Params)), nil
}

// CredentialParamsForPaymentID loads provider params for a collect payment row.
func CredentialParamsForPaymentID(ctx context.Context, paymentID int64, provider string) (map[string]string, error) {
	if paymentID <= 0 {
		return nil, nil
	}
	payment, err := model.Find[Payment](ctx, paymentID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if provider != "" && payment.Provider != "" && payment.Provider != provider {
		return nil, fmt.Errorf("payments: provider mismatch for payment %d", payment.ID)
	}
	return ProviderParamsForRecord(ctx, provider, payment.Metadata)
}

// CredentialParamsForPayoutID loads provider params for a payout row.
func CredentialParamsForPayoutID(ctx context.Context, payoutID int64, provider string) (map[string]string, error) {
	if payoutID <= 0 {
		return nil, nil
	}
	payout, err := model.Find[Payout](ctx, payoutID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if provider != "" && payout.Provider != "" && payout.Provider != provider {
		return nil, fmt.Errorf("payments: provider mismatch for payout %d", payout.ID)
	}
	return ProviderParamsForRecord(ctx, provider, payout.Metadata)
}
