package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createScheduledTaskRunsTable(ctx context.Context) error {
	return schema.Create(ctx, "scheduled_task_runs", func(table *schema.Blueprint) {
		table.ID()
		table.String("task_name")
		table.Timestamp("started_at")
		table.Timestamp("finished_at")
		table.BigInteger("duration_ms").Default(0)
		table.Boolean("success").Default(true)
		table.Text("error").Nullable()
		table.Text("output").Nullable()
		table.String("trigger")
		table.BigInteger("operator_id").Nullable()
		table.Timestamps()

		table.Index("task_name", "id")
	})
}
