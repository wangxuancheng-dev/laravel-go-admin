package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createPlanAddonsTable holds the extras sold next to a plan, each billed at
// its own Stripe price.
func createPlanAddonsTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_addons", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Unique()
		table.String("name")
		table.String("stripe_price").Unique()
		table.String("description").Default("")
		table.Integer("sort").Default(0)
		table.Boolean("enabled").Default(true)
		table.Timestamps()
	})
}

// createTenantAddonsTable records which add-ons a tenant's subscription carries.
func createTenantAddonsTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_addons", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Constrained().CascadeOnDelete()
		table.ForeignID("addon_id").References("plan_addons").CascadeOnDelete()
		table.Boolean("active").Default(true)
		table.Timestamps()

		table.Unique("tenant_id", "addon_id")
		table.Index("addon_id")
	})
}
