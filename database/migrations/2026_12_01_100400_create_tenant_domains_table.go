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
		table.String("purpose").Default("")
		table.String("status").Default("verified")
		table.String("verification_token").Default("")
		table.Timestamp("verified_at").Nullable()
		table.Timestamps()

		table.Index("tenant_id")
		table.Index("status")
	})
}
