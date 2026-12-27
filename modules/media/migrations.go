package media

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

// The list indexes keep cursor pages, name and alt search, mime filters and
// folder counts fast on large libraries; path backs the lookup from a pasted
// URL to its file, and checksum the one from an upload to the identical file
// already stored.
func createMediaFilesTable(ctx context.Context) error {
	err := schema.Create(ctx, "media_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("folder_id").Nullable().References("media_folders").NullOnDelete()
		table.String("name")
		table.String("alt").Length(500).Default("")
		table.String("path")
		table.String("mime")
		table.BigInteger("size")
		table.Integer("width").Nullable()
		table.Integer("height").Nullable()
		table.String("checksum").Default("")
		table.String("source").Default(SourceLibrary)
		table.String("visibility").Default(VisibilityPublic)
		table.String("upload_id").Nullable()
		table.Timestamps()
		table.SoftDeletes()

		table.Index("user_id")
		table.Index("deleted_at", "id")
		table.Index("mime")
		table.Index("path")
		table.Index("checksum")
		table.Index("source")
		table.Index("folder_id", "deleted_at")
	})
	if err != nil {
		return err
	}
	if err := schemautil.SearchIndex(ctx, "media_files", "name"); err != nil {
		return err
	}
	return schemautil.SearchIndex(ctx, "media_files", "alt")
}

// createMediaFoldersTable is one level of folders: enough to sort a library,
// without a tree to move and merge.
func createMediaFoldersTable(ctx context.Context) error {
	return schema.Create(ctx, "media_folders", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()

		table.Unique("name")
	})
}

// createMediaSharesTable holds links that let someone without an account open
// one private file until they expire. Only the token's hash is stored.
func createMediaSharesTable(ctx context.Context) error {
	return schema.Create(ctx, "media_shares", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("media_file_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("token_hash")
		table.Timestamp("expires_at")
		table.Timestamps()

		table.Unique("token_hash")
		table.Index("user_id")
		table.Index("media_file_id")
	})
}

func createMediaUsagesTable(ctx context.Context) error {
	err := schema.Create(ctx, "media_usages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("media_file_id").Constrained().CascadeOnDelete()
		table.String("usable_type")
		table.BigInteger("usable_id")
		table.String("label")
		table.Timestamps()

		table.Unique("media_file_id", "usable_type", "usable_id")
		table.Index("usable_type", "usable_id")
	})
	if err != nil {
		return err
	}
	return schemautil.SearchIndex(ctx, "media_usages", "label")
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
