package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRolesTable(ctx context.Context) error {
	err := schema.Create(ctx, "roles", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug")
		table.String("description").Nullable()
		table.Timestamps()
		table.SoftDeletes()
	})
	if err != nil {
		return err
	}
	return uniqueAmongActive(ctx, "roles_slug_unique", "roles", "slug")
}
