package media

import (
	"context"

	"go.laravel.com/schema"
)

func createMediaFilesTable(ctx context.Context) error {
	return schema.Create(ctx, "media_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("path")
		table.String("mime")
		table.BigInteger("size")
		table.String("upload_id").Nullable()
		table.Timestamps()
		table.SoftDeletes()

		table.Index("user_id")
	})
}
