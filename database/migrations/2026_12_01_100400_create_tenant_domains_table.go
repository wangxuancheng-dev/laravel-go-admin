package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTenantDomainsTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_domains", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Constrained().CascadeOnDelete()
		table.String("host").Unique()
		table.Boolean("is_primary").Default(false)
		table.Timestamps()

		table.Index("tenant_id")
	})
}
