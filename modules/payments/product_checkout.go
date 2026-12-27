package payments

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
)

// ErrProductUnavailable means the product can't take new payments now:
// it or its credential is disabled, its channel isn't installed, or it isn't
// offered here.
var ErrProductUnavailable = errors.New("payments: product unavailable")

// LoadProduct pulls an active product and its credential config.
func LoadProduct(ctx context.Context, id int64) (Product, Credential, CredentialConfig, error) {
	product, cred, cfg, err := loadAnyProduct(ctx, id)
	if err != nil {
		return Product{}, Credential{}, nil, err
	}
	if product.Status != ProductActive {
		return Product{}, Credential{}, nil, fmt.Errorf("%w: product disabled", ErrProductUnavailable)
	}
	if cred.Status != CredentialActive {
		return Product{}, Credential{}, nil, fmt.Errorf("%w: credential disabled", ErrProductUnavailable)
	}
	if module.PaymentProviderNamed(product.Provider) == nil {
		return Product{}, Credential{}, nil, fmt.Errorf("%w: channel not installed", ErrProductUnavailable)
	}
	return product, cred, cfg, nil
}

// loadAnyProduct is LoadProduct for payments already made, which must still
// settle and refund after their product or its credential is disabled.
func loadAnyProduct(ctx context.Context, id int64) (Product, Credential, CredentialConfig, error) {
	product, err := model.Find[Product](ctx, id)
	if err != nil {
		return Product{}, Credential{}, nil, err
	}
	cred, err := model.Find[Credential](ctx, product.CredentialID)
	if err != nil {
		return Product{}, Credential{}, nil, err
	}
	cfg, err := OpenConfig(ctx, cred.Config)
	if err != nil {
		return Product{}, Credential{}, nil, err
	}
	return product, cred, cfg, nil
}

// CollectWithProduct creates a collect payment using a product's credential.
// amountMajor is in whole currency units (converted by product.AmountScale).
func CollectWithProduct(ctx context.Context, productID int64, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	product, _, cfg, err := LoadProduct(ctx, productID)
	if err != nil {
		return Payment{}, module.PaymentCheckoutResult{}, err
	}
	if product.Direction == DirectionPayout {
		return Payment{}, module.PaymentCheckoutResult{}, fmt.Errorf("payments: product is payout-only")
	}
	if in.Amount > 0 {
		if err := AssertMajorInRange(ctx, product, in.Amount); err != nil {
			return Payment{}, module.PaymentCheckoutResult{}, err
		}
	}
	in.Provider = product.Provider
	in.Currency = product.Currency
	in.AmountScale = product.AmountScale
	if in.Amount > 0 && product.AmountScale > 1 {
		in.Amount = ScaleAmount(in.Amount, product.AmountScale)
	}
	params := MergeParams(
		DecodeParams(product.Params),
		map[string]string{"pay_method": product.PayMethod},
		in.Params,
	)
	in.Params = ProviderParams(product.Provider, cfg, params)
	if in.Metadata == nil {
		in.Metadata = map[string]string{}
	}
	in.Metadata["product_id"] = strconv.FormatInt(product.ID, 10)
	if in.Metadata["product_source"] == "" {
		in.Metadata["product_source"] = CollectSourceLocal
	}
	return Create(ctx, in)
}

// CollectBillingProduct collects through a platform product that billing may
// use (scope billing or both) and records it as a platform product so notify
// loads the credential from the platform database.
func CollectBillingProduct(platform context.Context, productID int64, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	product, err := model.Find[Product](platform, productID)
	if err != nil {
		return Payment{}, module.PaymentCheckoutResult{}, err
	}
	if !BillingUsable(product) {
		return Payment{}, module.PaymentCheckoutResult{}, fmt.Errorf("payments: product not available for billing")
	}
	if in.Metadata == nil {
		in.Metadata = map[string]string{}
	}
	in.Metadata["product_source"] = CollectSourcePlatform
	return CollectWithProduct(platform, productID, in)
}

// BillingUsable reports whether a product can take tenant billing payments:
// active, collect-capable, scoped for billing and its provider is configured.
func BillingUsable(p Product) bool {
	// Stripe bills plans by price id through the subscription path, not by amount.
	if p.Status != ProductActive || p.Direction == DirectionPayout || p.Provider == "stripe" {
		return false
	}
	if p.ScopeUse != ScopeBilling && p.ScopeUse != ScopeBoth && p.ScopeUse != "" {
		return false
	}
	return Enabled(context.Background(), p.Provider)
}

// BillingProducts lists the platform products tenants can pay billing with.
func BillingProducts(platform context.Context) ([]Product, error) {
	all, err := model.Query[Product]().Where("status", "=", ProductActive).OrderBy("id").Get(platform)
	if err != nil {
		return nil, err
	}
	var out []Product
	for _, p := range all {
		if BillingUsable(p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// PayoutWithProduct creates a payout using a product's credential.
func PayoutWithProduct(ctx context.Context, productID int64, in PayoutInput) (Payout, module.PaymentPayoutResult, error) {
	product, _, cfg, err := LoadProduct(ctx, productID)
	if err != nil {
		return Payout{}, module.PaymentPayoutResult{}, err
	}
	if product.Direction == DirectionCollect {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: product is collect-only")
	}
	if err := AssertMajorInRange(ctx, product, in.Amount); err != nil {
		return Payout{}, module.PaymentPayoutResult{}, err
	}
	in.Provider = product.Provider
	in.Currency = product.Currency
	in.AmountScale = product.AmountScale
	if in.Amount > 0 && product.AmountScale > 1 {
		in.Amount = ScaleAmount(in.Amount, product.AmountScale)
	}
	params := MergeParams(
		DecodeParams(product.Params),
		map[string]string{"account_type": product.AccountType},
		in.Params,
	)
	in.Params = ProviderParams(product.Provider, cfg, params)
	if in.Metadata == nil {
		in.Metadata = map[string]string{}
	}
	in.Metadata["product_id"] = strconv.FormatInt(product.ID, 10)
	in.Metadata["product_source"] = CollectSourceLocal
	return CreatePayout(ctx, in)
}

// PlatformProductGranted reports whether the tenant may use a platform product.
func PlatformProductGranted(platform context.Context, tenantID, productID int64) (bool, error) {
	_, err := model.Query[TenantProductGrant]().
		Where("tenant_id", "=", tenantID).
		Where("payment_product_id", "=", productID).
		Where("enabled", "=", true).
		First(platform)
	if err == nil {
		return true, nil
	}
	if db.IsNotFound(err) {
		return false, nil
	}
	return false, err
}
