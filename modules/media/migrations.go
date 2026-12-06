package media

import (
	"context"

	"go.laravel.com/schema"
)

// The list indexes keep cursor pages, prefix name search and mime filters fast
// on large libraries; path backs the lookup from a pasted URL to its file, and
// checksum the one from an upload to the identical file already stored.
func createMediaFilesTable(ctx context.Context) error {
	return schema.Create(ctx, "media_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("path")
		table.String("mime")
		table.BigInteger("size")
		table.String("checksum").Default("")
		table.String("source").Default(SourceLibrary)
		table.String("visibility").Default(VisibilityPublic)
		table.String("upload_id").Nullable()
		table.Timestamps()
		table.SoftDeletes()

		table.Index("user_id")
		table.Index("deleted_at", "id")
		table.Index("name")
		table.Index("mime")
		table.Index("path")
		table.Index("checksum")
		table.Index("source")
	})
}

func createMediaUsagesTable(ctx context.Context) error {
	return schema.Create(ctx, "media_usages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("media_file_id").Constrained().CascadeOnDelete()
		table.String("usable_type")
		table.BigInteger("usable_id")
		table.String("label")
		table.Timestamps()

		table.Unique("media_file_id", "usable_type", "usable_id")
		table.Index("usable_type", "usable_id")
	})
}

// createMediaVariantsTable holds copies derived from a file, such as
// watermarked ones. The unique key is what makes asking for the same copy
// twice reuse it.
func createMediaVariantsTable(ctx context.Context) error {
	return schema.Create(ctx, "media_variants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("media_file_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("fingerprint")
		table.String("path")
		table.String("mime")
		table.BigInteger("size")
		table.Timestamps()

		table.Unique("media_file_id", "kind", "fingerprint")
		table.Index("path")
	})
}
