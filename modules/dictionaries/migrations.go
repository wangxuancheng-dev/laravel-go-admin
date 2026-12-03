package dictionaries

import (
	"context"

	"go.laravel.com/schema"
)

func createDictionariesTable(ctx context.Context) error {
	return schema.Create(ctx, "dictionaries", func(table *schema.Blueprint) {
		table.ID()
		table.String("code")
		table.String("name")
		table.String("description").Nullable()
		table.Timestamps()

		table.Unique("code")
	})
}

func createDictionaryItemsTable(ctx context.Context) error {
	return schema.Create(ctx, "dictionary_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("dictionary_id").Constrained().CascadeOnDelete()
		table.String("label")
		table.String("value")
		table.Integer("sort").Default(0)
		table.Boolean("enabled").Default(true)
		table.Timestamps()

		table.Index("dictionary_id")
		table.Unique("dictionary_id", "value")
	})
}
