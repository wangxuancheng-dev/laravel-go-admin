package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTwoFactorToUsersTable(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "users", "two_factor_secret")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("two_factor_secret").Nullable()
		table.Text("two_factor_recovery_codes").Nullable()
		table.Timestamp("two_factor_confirmed_at").Nullable()
	})
}
