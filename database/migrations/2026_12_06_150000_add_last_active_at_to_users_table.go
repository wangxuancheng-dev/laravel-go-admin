package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addLastActiveAtToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Timestamp("last_active_at").Nullable()

		table.Index("last_active_at")
	})
}
