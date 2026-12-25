package migrations

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// createPlansTable starts with one plan per tier; free must always exist.
func createPlansTable(ctx context.Context) error {
	if err := schema.Create(ctx, "plans", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Unique()
		table.String("name")
		table.String("tier")
		table.String("stripe_price").Default("")
		table.Boolean("self_serve").Default(false)
		table.Integer("sort").Default(0)
		// pay_* prices a plan for non-Stripe renewals: amount in whole
		// currency units, currency code, and days one payment extends.
		table.BigInteger("pay_amount").Default(0)
		table.String("pay_currency").Default("")
		table.Integer("pay_days").Default(30)
		table.String("pay_period_unit").Default("day")
		table.Timestamps()
	}); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i, plan := range []struct{ slug, name string }{
		{"free", "Free"}, {"pro", "Pro"}, {"enterprise", "Enterprise"},
	} {
		if err := db.Table("plans").Insert(ctx, db.Values{
			"slug": plan.slug, "name": plan.name, "tier": plan.slug,
			"self_serve": plan.slug != "free",
			"sort":       (i + 1) * 10, "created_at": now, "updated_at": now,
		}); err != nil {
			return err
		}
	}
	return nil
}
