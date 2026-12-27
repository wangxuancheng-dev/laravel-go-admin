package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAPIClientsTable(ctx context.Context) error {
	return schema.Create(ctx, "api_clients", func(table *schema.Blueprint) {
		table.ID()
		// Null is a service account, so a deleted user's clients must go with
		// them rather than become one.
		table.ForeignID("user_id").Nullable().Constrained().CascadeOnDelete()
		table.String("name")
		table.String("key_hash").Unique()
		table.String("scopes").Length(1000).Default("*")
		table.String("allowed_ips").Length(1000).Default("")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()

		table.Index("user_id")
	})
}
