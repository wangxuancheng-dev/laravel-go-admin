package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPermissionsTable(ctx context.Context) error {
	return schema.Create(ctx, "permissions", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug").Unique()
		table.String("group").Nullable()
		table.Timestamps()
	})
}
