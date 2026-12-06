package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createPlanEntitlementsTable holds each plan's saved choice per feature; a
// feature without a row keeps its module default.
func createPlanEntitlementsTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_entitlements", func(table *schema.Blueprint) {
		table.ID()
		table.String("plan")
		table.String("feature")
		table.Boolean("enabled").Default(true)
		table.Timestamps()

		table.Unique("plan", "feature")
		table.Index("plan")
	})
}
