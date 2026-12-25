package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createOperationLogsTable(ctx context.Context) error {
	return schema.Create(ctx, "operation_logs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Nullable().References("users").NullOnDelete()
		table.String("method")
		table.String("path")
		table.String("ip").Nullable()
		table.Text("user_agent").Nullable()
		table.Integer("status").Default(0)
		table.Text("changes").Nullable()
		table.Timestamps()

		table.Index("user_id")
		table.Index("created_at")
		table.Index("path")
	})
}
