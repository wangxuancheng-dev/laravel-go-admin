package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A saved row records the platform's choice either way, so a feature with no
// row for a plan, such as one a newer module adds, keeps the module's default.
func addEnabledToPlanEntitlementsTable(ctx context.Context) error {
	return schema.Alter(ctx, "plan_entitlements", func(table *schema.Blueprint) {
		table.Boolean("enabled").Default(true)
	})
}
