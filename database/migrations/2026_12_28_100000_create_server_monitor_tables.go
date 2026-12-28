package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createServerMonitorTables holds each process's last report and the problems
// the server monitor sees now; neither keeps history.
func createServerMonitorTables(ctx context.Context) error {
	if err := schema.Create(ctx, "server_processes", func(table *schema.Blueprint) {
		table.ID()
		table.String("identity").Unique()
		table.String("instance")
		table.String("host")
		table.String("role")
		table.Text("queues")
		table.String("version")
		table.Timestamp("started_at")
		table.Timestamp("seen_at")
		table.Integer("cpu_percent")
		table.BigInteger("memory_used")
		table.BigInteger("memory_total")
		table.BigInteger("disk_used")
		table.BigInteger("disk_total")
		table.Integer("db_in_use")
		table.Integer("db_max")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "server_alerts", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.Text("problem")
		table.Timestamp("started_at")
		table.Timestamp("notified_at").Nullable()
	})
}
