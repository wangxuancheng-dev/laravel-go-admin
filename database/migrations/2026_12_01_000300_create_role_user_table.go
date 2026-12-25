package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRoleUserTable(ctx context.Context) error {
	return schema.Create(ctx, "role_user", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("role_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Timestamps()

		table.Unique("role_id", "user_id")
		table.Index("user_id")
	})
}
