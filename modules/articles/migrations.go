package articles

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

func createArticlesTable(ctx context.Context) error {
	err := schema.Create(ctx, "articles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.String("slug")
		table.Text("body").Nullable()
		table.Boolean("published").Default(false)
		table.Boolean("watermark_images").Default(false)
		table.Timestamps()
		table.SoftDeletes()

		table.Index("user_id")
		table.Index("deleted_at", "id")
		table.Index("title")
		table.Index("published")
	})
	if err != nil {
		return err
	}
	return schemautil.UniqueAmongActive(ctx, "articles_slug_unique", "articles", "slug")
}
