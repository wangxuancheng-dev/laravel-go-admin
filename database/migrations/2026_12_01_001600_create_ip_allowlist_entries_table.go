package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createIPAllowlistEntriesTable(ctx context.Context) error {
	return schema.Create(ctx, "ip_allowlist_entries", func(table *schema.Blueprint) {
		table.ID()
		table.String("cidr")
		table.String("note").Nullable()
		table.Timestamps()

		table.Unique("cidr")
	})
}
