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
		table.Timestamps()
		table.SoftDeletes()

		table.Index("user_id")
	})
	if err != nil {
		return err
	}
	return schemautil.UniqueAmongActive(ctx, "articles_slug_unique", "articles", "slug")
}

func addArticlesListIndexes(ctx context.Context) error {
	return schemautil.EnsureIndexes(ctx, "articles",
		[]string{"deleted_at", "id"},
		[]string{"title"},
		[]string{"published"},
	)
}
