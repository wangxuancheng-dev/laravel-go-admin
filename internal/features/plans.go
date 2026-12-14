package features

import (
	"context"
	"slices"
	"strings"

	"app/models"
)

// Plans returns the slugs of the plans tenants can be on, in display order.
func Plans(ctx context.Context) []string {
	var out []string
	for _, plan := range Catalog(ctx) {
		out = append(out, plan.Slug)
	}
	return out
}

// Catalog returns the plans tenants can be on, in display order.
func Catalog(ctx context.Context) []models.Plan {
	EnsureLoaded(ctx)
	return loaded(ctx)
}

// Find returns the plan with slug.
func Find(ctx context.Context, slug string) (models.Plan, bool) {
	EnsureLoaded(ctx)
	return find(ctx, slug)
}

// NormalizePlan returns plan when it is known, otherwise the free plan.
func NormalizePlan(ctx context.Context, plan string) string {
	if _, ok := find(ctx, plan); ok {
		return plan
	}
	return models.FreePlan
}

// TierOf returns the tier whose module defaults plan keeps.
func TierOf(ctx context.Context, plan string) string {
	if p, ok := find(ctx, plan); ok {
		return p.Tier
	}
	return models.FreePlan
}

// PlanForPrice returns the plan billed at a Stripe price, or "".
func PlanForPrice(ctx context.Context, price string) string {
	price = strings.TrimSpace(price)
	if price == "" {
		return ""
	}
	for _, plan := range Catalog(ctx) {
		if plan.StripePrice == price {
			return plan.Slug
		}
	}
	return ""
}

func find(ctx context.Context, slug string) (models.Plan, bool) {
	plans := loaded(ctx)
	if i := slices.IndexFunc(plans, func(p models.Plan) bool { return p.Slug == slug }); i >= 0 {
		return plans[i], true
	}
	return models.Plan{}, false
}

func loaded(ctx context.Context) []models.Plan {
	c := cacheOf(ctx)
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.catalog == nil {
		return builtins()
	}
	return slices.Clone(c.catalog)
}

// builtins stands in for the plans table before it is read: one plan per tier.
func builtins() []models.Plan {
	var out []models.Plan
	for i, tier := range models.Tiers {
		out = append(out, models.Plan{Slug: tier, Name: strings.ToUpper(tier[:1]) + tier[1:], Tier: tier, Sort: (i + 1) * 10})
	}
	return out
}
