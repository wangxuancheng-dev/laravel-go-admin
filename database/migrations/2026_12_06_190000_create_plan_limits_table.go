package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createPlanLimitsTable replaces plan_quotas, one column per limit, with a row
// per plan and limit, so a module can declare a limit without a migration.
func createPlanLimitsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "plan_limits", func(table *schema.Blueprint) {
		table.ID()
		table.String("plan")
		table.String("slug")
		table.Integer("value")
		table.Timestamps()

		table.Unique("plan", "slug")
	}); err != nil {
		return err
	}
	return schema.Drop(ctx, "plan_quotas")
}
