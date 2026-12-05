package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addStorageConfigToTenants(ctx context.Context) error {
	return schema.Alter(ctx, "tenants", func(table *schema.Blueprint) {
		table.Text("storage_config").Nullable()
	})
}
