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

// recordProduct is the product a record's metadata names and the context of the
// database it is in; the id is 0 without one (e.g. Stripe subscription billing).
func recordProduct(ctx context.Context, meta map[string]string) (context.Context, int64) {
	id, _ := strconv.ParseInt(strings.TrimSpace(meta["product_id"]), 10, 64)
	if meta["product_source"] == CollectSourcePlatform {
		ctx = tenancy.Platform(ctx)
	}
	return ctx, id
}

// markProductUsed keeps the product a new record names from being deleted.
func markProductUsed(ctx context.Context, meta map[string]string) error {
	ctx, id := recordProduct(ctx, meta)
	if id <= 0 {
		return nil
	}
	n, err := model.Query[Product]().Where("id", "=", id).Where("used", "=", false).Update(ctx, db.Values{"used": true})
	if err != nil || n > 0 {
		return err
	}
	exists, err := model.Query[Product]().Where("id", "=", id).Exists(ctx)
	if err == nil && !exists {
		return fmt.Errorf("%w: product deleted", ErrProductUnavailable)
	}
	return err
}

// ProviderParamsForRecord resolves credential-driven params from a payment or
// payout metadata that stores product_id (+ optional product_source).
// Nil map means no product binding (e.g. Stripe subscription billing).
func ProviderParamsForRecord(ctx context.Context, provider, metadata string) (map[string]string, error) {
	loadCtx, pid := recordProduct(ctx, decodeMeta(metadata))
	if pid <= 0 {
		return nil, nil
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
