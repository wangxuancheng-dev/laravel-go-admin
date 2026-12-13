package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// indexOperationLogsPath serves a record's change history, which reads the
// log by path (oplog.History).
func indexOperationLogsPath(ctx context.Context) error {
	return schema.Alter(ctx, "operation_logs", func(table *schema.Blueprint) {
		table.Index("path")
	})
}
