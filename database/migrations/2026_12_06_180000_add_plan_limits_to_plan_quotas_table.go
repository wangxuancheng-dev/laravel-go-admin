package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addPlanLimitsToPlanQuotasTable(ctx context.Context) error {
	if err := schema.Alter(ctx, "plan_quotas", func(table *schema.Blueprint) {
		table.Integer("users").Default(0)
		table.Integer("backup_keep").Default(0)
		table.Integer("log_days").Default(0)
	}); err != nil {
		return err
	}
	// Saved plans get the defaults the code ships with, not 0 (unlimited).
	for plan, limits := range map[string][3]int{"free": {3, 3, 30}, "pro": {20, 14, 180}, "enterprise": {0, 30, 0}} {
		if _, err := db.Table("plan_quotas").Where("plan", "=", plan).
			Update(ctx, db.Values{"users": limits[0], "backup_keep": limits[1], "log_days": limits[2]}); err != nil {
			return err
		}
	}
	return nil
}
