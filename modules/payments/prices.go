package payments

import (
	"context"
	"strings"

	"app/internal/module"
)

// CatalogPricesEnabled reports whether any payment provider can list
// subscription catalog prices for ctx.
func CatalogPricesEnabled(ctx context.Context) bool {
	for _, p := range module.PaymentProviders() {
		if p.Prices == nil || !providerReady(ctx, p) {
			continue
		}
		return true
	}
	return false
}

// CatalogPricesURL is a dashboard link to create or browse catalog prices,
// or empty when no enabled provider exposes one.
func CatalogPricesURL(ctx context.Context) string {
	for _, p := range module.PaymentProviders() {
		if p.PricesURL == nil || !providerReady(ctx, p) {
			continue
		}
		if u := strings.TrimSpace(p.PricesURL()); u != "" {
			return u
		}
	}
	return ""
}

func providerReady(ctx context.Context, p module.PaymentProvider) bool {
	if p.Configured != nil {
		return p.Configured(ctx)
	}
	if p.Enabled != nil {
		return p.Enabled()
	}
	return true
}

// CatalogPrices returns active recurring prices from every enabled provider
// that exposes them. A provider error is ignored so the form still loads.
// Always returns a non-nil slice for stable Inertia props.
func CatalogPrices(ctx context.Context) []module.PaymentPrice {
	out := []module.PaymentPrice{}
	for _, p := range module.PaymentProviders() {
		if p.Prices == nil || !providerReady(ctx, p) {
			continue
		}
		list, err := p.Prices(ctx)
		if err != nil {
			continue
		}
		out = append(out, list...)
	}
	return out
}

// LookupCatalogPrice finds a price by ID in the active catalog, then falls
// back to each provider's single-price fetch (covers inactive prices still
// saved on a plan).
func LookupCatalogPrice(ctx context.Context, id string) (module.PaymentPrice, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return module.PaymentPrice{}, false
	}
	for _, p := range CatalogPrices(ctx) {
		if p.ID == id {
			return p, true
		}
	}
	for _, p := range module.PaymentProviders() {
		if p.Price == nil || !providerReady(ctx, p) {
			continue
		}
		price, err := p.Price(ctx, id)
		if err == nil && price.ID != "" {
			return price, true
		}
	}
	return module.PaymentPrice{}, false
}

// EnsureCatalogPrice keeps a saved price ID in the select options even when
// it is no longer returned by the active list.
func EnsureCatalogPrice(ctx context.Context, prices []module.PaymentPrice, id string) []module.PaymentPrice {
	id = strings.TrimSpace(id)
	if id == "" {
		return prices
	}
	for _, p := range prices {
		if p.ID == id {
			return prices
		}
	}
	if p, ok := LookupCatalogPrice(ctx, id); ok {
		return append([]module.PaymentPrice{p}, prices...)
	}
	return append([]module.PaymentPrice{{ID: id}}, prices...)
}
