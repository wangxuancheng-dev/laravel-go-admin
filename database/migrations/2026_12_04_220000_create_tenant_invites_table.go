package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTenantInvitesTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_invites", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Constrained().CascadeOnDelete()
		table.String("code").Unique()
		table.Timestamp("expires_at")
		table.Timestamp("consumed_at").Nullable()
		table.Timestamps()
		table.Index("tenant_id")
		table.Index("expires_at")
	})
}
