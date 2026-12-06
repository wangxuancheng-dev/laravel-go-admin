package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addSessionVersionToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Integer("session_version").Default(0)
	})
}
