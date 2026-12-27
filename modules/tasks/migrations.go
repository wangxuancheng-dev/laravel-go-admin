package tasks

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

func createTasksTable(ctx context.Context) error {
	err := schema.Create(ctx, "tasks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("title")
		table.Text("description").Nullable()
		table.String("status").Default("open")
		table.Timestamp("due_at").Nullable()
		table.Timestamps()

		table.Index("user_id")
		table.Index("status", "id")
	})
	if err != nil {
		return err
	}
	return schemautil.SearchIndex(ctx, "tasks", "title")
}
