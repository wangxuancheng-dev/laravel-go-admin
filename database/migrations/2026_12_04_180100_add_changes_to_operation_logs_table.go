package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addChangesToOperationLogsTable(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "operation_logs", "changes")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	return schema.Alter(ctx, "operation_logs", func(table *schema.Blueprint) {
		table.Text("changes").Nullable()
	})
}
