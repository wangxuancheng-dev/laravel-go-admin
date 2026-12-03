package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addPlanLifecycleToTenantsTable(ctx context.Context) error {
	hasTrial, err := schema.HasColumn(ctx, "tenants", "trial_ends_at")
	if err != nil {
		return err
	}
	hasExpiry, err := schema.HasColumn(ctx, "tenants", "plan_expires_at")
	if err != nil {
		return err
	}
	if hasTrial && hasExpiry {
		return nil
	}
	return schema.Alter(ctx, "tenants", func(table *schema.Blueprint) {
		if !hasTrial {
			table.Timestamp("trial_ends_at").Nullable()
		}
		if !hasExpiry {
			table.Timestamp("plan_expires_at").Nullable()
		}
	})
}
