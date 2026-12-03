package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addPlanToTenantsTable(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "tenants", "plan")
	if err != nil || has {
		return err
	}
	return schema.Alter(ctx, "tenants", func(table *schema.Blueprint) {
		table.String("plan").Default("free")
	})
}
