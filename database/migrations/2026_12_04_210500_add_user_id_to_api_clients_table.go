package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addUserIDToAPIClientsTable(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "api_clients", "user_id")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	return schema.Alter(ctx, "api_clients", func(table *schema.Blueprint) {
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
	})
}
