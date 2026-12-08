package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addScheduledTaskRunOutput(ctx context.Context) error {
	return schema.Alter(ctx, "scheduled_task_runs", func(table *schema.Blueprint) {
		table.Text("output").Nullable()
	})
}
