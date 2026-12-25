package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createImportJobsTable(ctx context.Context) error {
	return schema.Create(ctx, "import_jobs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("status")
		table.String("path").Nullable()
		table.String("error_path").Nullable()
		table.Text("error").Nullable()
		table.Integer("rows").Default(0)
		table.Integer("failed").Default(0)
		table.Timestamps()
		table.Index("user_id", "id")
	})
}
