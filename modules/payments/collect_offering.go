package payments

import (
	"context"

	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

// CollectMethod is a C-end collect method the tenant has enabled, resolved
// for one request. Business layers (orders) take one, price against it, then
// start the payment with Collect.
type CollectMethod struct {
	Source  string
	Product Product
	cfg     CredentialConfig
}

// ResolveCollect loads an enabled, storefront-usable collect offering.
func ResolveCollect(ctx context.Context, source string, sourceID int64) (CollectMethod, error) {
	product, cfg, err := resolveEnabledOffering(ctx, source, sourceID, DirectionCollect)
	if err != nil {
		return CollectMethod{}, err
	}
	return CollectMethod{Source: source, Product: product, cfg: cfg}, nil
}

// Amount converts whole currency units to the amount the payment records.
func (m CollectMethod) Amount(major int64) int64 {
	return ScaleAmount(major, m.Product.AmountScale)
}

// Currency is the lowercase currency the payment will carry.
func (m CollectMethod) Currency() string {
	return normalizeCurrency(m.Product.Currency)
}

// Collect creates the payment. in.Amount is in whole currency units; callback
// and return URLs default to this tenant's host and may be overridden by
// in.Params.
func (m CollectMethod) Collect(r *web.Request, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	if err := AssertMajorInRange(m.Product, in.Amount); err != nil {
		return Payment{}, module.PaymentCheckoutResult{}, err
	}
	in.Params = MergeParams(map[string]string{
		"callback_url": NotifyURL(r.Root(), m.Product.Provider),
		"return_url":   r.Root() + tenancy.Path(r, "/pay"),
	}, in.Params)
	return collectWithLoaded(r, m.Source, m.Product, m.cfg, in)
}
