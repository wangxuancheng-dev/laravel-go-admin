package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTenantUsageTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_usage", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Constrained().CascadeOnDelete()
		table.String("day").Length(10)
		table.BigInteger("api_calls").Default(0)
		table.Timestamps()

		table.Unique("tenant_id", "day")
		table.Index("day")
	})
}
