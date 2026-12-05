package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTenantOperationsTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_operations", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("tenant_id")
		table.String("tenant_code")
		table.String("kind")
		table.String("status")
		table.String("backup").Nullable()
		table.Text("message").Nullable()
		table.BigInteger("operator_id").Nullable()
		table.String("operator_name")
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("tenant_id", "status")
		table.Index("tenant_code")
	})
}
