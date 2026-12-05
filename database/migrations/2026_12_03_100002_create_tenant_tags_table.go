package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTenantTagsTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_tags", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Constrained().CascadeOnDelete()
		table.String("tag").Length(50)
		table.Timestamps()

		table.Unique("tenant_id", "tag")
		table.Index("tag")
	})
}
