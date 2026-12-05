package media

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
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

func addMediaSourceAndUsages(ctx context.Context) error {
	hasSource, err := schema.HasColumn(ctx, "media_files", "source")
	if err != nil {
		return err
	}
	if !hasSource {
		if err := schema.Alter(ctx, "media_files", func(table *schema.Blueprint) {
			table.String("source").Default(SourceLibrary)
			table.Index("source")
		}); err != nil {
			return err
		}
	}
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

// addMediaListIndexes speeds cursor listing, prefix name search, and mime filters
// on large libraries (hundreds of thousands of rows).
func addMediaListIndexes(ctx context.Context) error {
	return schemautil.EnsureIndexes(ctx, "media_files",
		[]string{"deleted_at", "id"},
		[]string{"name"},
		[]string{"mime"},
	)
}

// addMediaPathIndex backs the exact path lookup that maps pasted media URLs
// in article bodies to their files.
func addMediaPathIndex(ctx context.Context) error {
	return schemautil.EnsureIndexes(ctx, "media_files", []string{"path"})
}
