package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createPlanLimitsTable holds each plan's saved value per limit; a limit
// without a row keeps its module default.
func createPlanLimitsTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_limits", func(table *schema.Blueprint) {
		table.ID()
		table.String("plan")
		table.String("slug")
		table.Integer("value")
		table.Timestamps()

		table.Unique("plan", "slug")
	})
}
