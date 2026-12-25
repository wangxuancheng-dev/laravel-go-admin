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
		table.ForeignID("category_id").Nullable().References("article_categories").NullOnDelete()
		table.Boolean("published").Default(false)
		table.Boolean("watermark_images").Default(false)
		table.String("seo_title").Default("")
		table.String("seo_description").Default("")
		table.Boolean("hide_from_search").Default(false)
		table.Boolean("unlisted").Default(false)
		table.Timestamps()
		table.SoftDeletes()

		table.Index("user_id")
		table.Index("deleted_at", "id")
		table.Index("published")
		table.Index("category_id")
	})
	if err != nil {
		return err
	}
	if err := schemautil.UniqueAmongActive(ctx, "articles_slug_unique", "articles", "slug"); err != nil {
		return err
	}
	if err := schemautil.SearchIndex(ctx, "articles", "title"); err != nil {
		return err
	}
	_, err = schemautil.TrigramIndex(ctx, "articles", "slug")
	return err
}

// createArticleCategoriesTable is one level of categories, ordered by
// position: a site's sections, without a tree to move and merge.
func createArticleCategoriesTable(ctx context.Context) error {
	return schema.Create(ctx, "article_categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug")
		table.Integer("position").Default(0)
		table.Timestamps()

		table.Unique("name")
		table.Unique("slug")
		table.Index("position")
	})
}
