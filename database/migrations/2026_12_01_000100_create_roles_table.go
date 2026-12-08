package migrations

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

func createRolesTable(ctx context.Context) error {
	err := schema.Create(ctx, "roles", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug")
		table.String("description").Nullable()
		table.String("data_scope").Default("all")
		table.Timestamps()
		table.SoftDeletes()
	})
	if err != nil {
		return err
	}
	return schemautil.UniqueAmongActive(ctx, "roles_slug_unique", "roles", "slug")
}
