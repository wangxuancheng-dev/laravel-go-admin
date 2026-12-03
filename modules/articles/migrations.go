package articles

import (
	"context"

	"go.laravel.com/schema"
)

func createArticlesTable(ctx context.Context) error {
	return schema.Create(ctx, "articles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.String("slug").Unique()
		table.Text("body").Nullable()
		table.Boolean("published").Default(false)
		table.Timestamps()

		table.Index("user_id")
	})
}
