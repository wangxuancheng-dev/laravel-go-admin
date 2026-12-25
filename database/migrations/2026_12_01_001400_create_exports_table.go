package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createExportsTable(ctx context.Context) error {
	return schema.Create(ctx, "exports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("status") // queued, running, ready, failed
		table.String("path").Nullable()
		table.Text("error").Nullable()
		table.Integer("rows").Default(0)
		table.Boolean("truncated").Default(false)
		table.Timestamps()
		table.Index("user_id", "id")
	})
}
