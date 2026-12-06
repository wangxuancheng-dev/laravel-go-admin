package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDisabledAtToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Timestamp("disabled_at").Nullable()

		table.Index("disabled_at")
	})
}
