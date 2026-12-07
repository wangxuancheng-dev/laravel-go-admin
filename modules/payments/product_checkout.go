package payments

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
)

// LoadProduct pulls an active product and its credential config.
func LoadProduct(ctx context.Context, id int64) (Product, Credential, CredentialConfig, error) {
	product, err := model.Find[Product](ctx, id)
	if err != nil {
		return Product{}, Credential{}, nil, err
	}
	if product.Status != ProductActive {
		return Product{}, Credential{}, nil, fmt.Errorf("payments: product disabled")
	}
	cred, err := model.Find[Credential](ctx, product.CredentialID)
	if err != nil {
		return Product{}, Credential{}, nil, err
	}
	if cred.Status != CredentialActive {
		return Product{}, Credential{}, nil, fmt.Errorf("payments: credential disabled")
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
	if product.Direction != DirectionCollect && product.Direction != "" {
		// allow both scopes; direction must be collect
	}
	if product.Direction == DirectionPayout {
		return Payment{}, module.PaymentCheckoutResult{}, fmt.Errorf("payments: product is payout-only")
	}
	in.Provider = product.Provider
	in.Currency = product.Currency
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
	in.Metadata["product_source"] = OfferingSourceLocal
	return Create(ctx, in)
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
	in.Provider = product.Provider
	in.Currency = product.Currency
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
	in.Metadata["product_source"] = OfferingSourceLocal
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
