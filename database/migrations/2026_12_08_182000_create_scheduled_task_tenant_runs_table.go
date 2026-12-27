package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createScheduledTaskTenantRunsTable(ctx context.Context) error {
	return schema.Create(ctx, "scheduled_task_tenant_runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("run_id").Nullable().References("scheduled_task_runs").CascadeOnDelete()
		table.String("task_name")
		table.BigInteger("tenant_id").Index()
		table.String("tenant_code")
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Index()
		table.BigInteger("duration_ms").Default(0)
		table.Boolean("success").Default(true)
		table.Text("error").Nullable()
		table.Text("output").Nullable()
		table.Timestamps()

		table.Index("run_id")
		table.Index("task_name", "id")
		table.Index("task_name", "tenant_code")
	})
}
