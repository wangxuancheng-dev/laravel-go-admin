package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addAvatarToUsersTable(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "users", "avatar")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("avatar").Nullable()
	})
}
