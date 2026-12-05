package tasks

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

func createTasksTable(ctx context.Context) error {
	return schema.Create(ctx, "tasks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.Text("description").Nullable()
		table.String("status").Default("open")
		table.Timestamp("due_at").Nullable()
		table.Timestamps()
		table.Index("user_id")
		table.Index("status")
	})
}

func addTasksListIndexes(ctx context.Context) error {
	return schemautil.EnsureIndexes(ctx, "tasks",
		[]string{"title"},
		[]string{"status", "id"},
	)
}
