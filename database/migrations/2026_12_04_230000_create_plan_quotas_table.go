package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlanQuotasTable(ctx context.Context) error {
	return schema.Create(ctx, "plan_quotas", func(table *schema.Blueprint) {
		table.ID()
		table.String("plan")
		table.Integer("per_minute")
		table.Integer("per_day")
		table.Integer("storage_mb").Default(0)
		table.Timestamps()

		table.Unique("plan")
	})
}
