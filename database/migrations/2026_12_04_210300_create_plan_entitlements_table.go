package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlanEntitlementsTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_entitlements", func(table *schema.Blueprint) {
		table.ID()
		table.String("plan")
		table.String("feature")
		table.Timestamps()

		table.Unique("plan", "feature")
		table.Index("plan")
	})
}
