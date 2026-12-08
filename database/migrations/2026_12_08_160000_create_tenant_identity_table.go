package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createTenantIdentityTable stamps which platform tenant a database belongs to
// so failover cannot point a host at another tenant's restored copy.
func createTenantIdentityTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_identity", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("tenant_id")
		table.String("code")
		table.Timestamps()

		table.Unique("tenant_id")
		table.Unique("code")
	})
}
