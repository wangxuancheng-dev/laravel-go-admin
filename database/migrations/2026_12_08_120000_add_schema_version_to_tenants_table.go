package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addSchemaVersionToTenantsTable(ctx context.Context) error {
	return schema.Alter(ctx, "tenants", func(table *schema.Blueprint) {
		table.String("schema_version").Nullable()
		table.Index("schema_version", "id")
	})
}
