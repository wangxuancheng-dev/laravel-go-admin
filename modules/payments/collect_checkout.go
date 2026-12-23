package payments

import (
	"context"

	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

// CollectCheckout is an enabled collect method resolved for one request.
// Business layers (orders) take one, price against it, then start the payment
// with Collect.
type CollectCheckout struct {
	Source  string
	Product Product
	cfg     CredentialConfig
}

// ResolveCollect loads an enabled collect method usable on /pay.
func ResolveCollect(ctx context.Context, source string, sourceID int64) (CollectCheckout, error) {
	product, cfg, err := resolveEnabledCollect(ctx, source, sourceID, DirectionCollect)
	if err != nil {
		return CollectCheckout{}, err
	}
	return CollectCheckout{Source: source, Product: product, cfg: cfg}, nil
}

// Amount converts whole currency units to the amount the payment records.
func (m CollectCheckout) Amount(major int64) int64 {
	return ScaleAmount(major, m.Product.AmountScale)
}

// Currency is the lowercase currency the payment will carry.
func (m CollectCheckout) Currency() string {
	return normalizeCurrency(m.Product.Currency)
}

// Collect creates the payment. in.Amount is in whole currency units; callback
// and return URLs default to this tenant's host and may be overridden by
// in.Params.
func (m CollectCheckout) Collect(r *web.Request, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	if err := AssertMajorInRange(r, m.Product, in.Amount); err != nil {
		return Payment{}, module.PaymentCheckoutResult{}, err
	}
	in.Params = MergeParams(map[string]string{
		"callback_url": NotifyURL(r.Root(), m.Product.Provider),
		"return_url":   r.Root() + tenancy.Path(r, "/pay"),
	}, in.Params)
	return collectWithLoaded(r, m.Source, m.Product, m.cfg, in)
}
