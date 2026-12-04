package dictionaries

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

func createDictionariesTable(ctx context.Context) error {
	err := schema.Create(ctx, "dictionaries", func(table *schema.Blueprint) {
		table.ID()
		table.String("code")
		table.String("name")
		table.String("description").Nullable()
		table.Timestamps()
		table.SoftDeletes()
	})
	if err != nil {
		return err
	}
	return schemautil.UniqueAmongActive(ctx, "dictionaries_code_unique", "dictionaries", "code")
}

func createDictionaryItemsTable(ctx context.Context) error {
	err := schema.Create(ctx, "dictionary_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("dictionary_id").Constrained().CascadeOnDelete()
		table.String("label")
		table.String("value")
		table.Integer("sort").Default(0)
		table.Boolean("enabled").Default(true)
		table.Timestamps()
		table.SoftDeletes()

		table.Index("dictionary_id")
	})
	if err != nil {
		return err
	}
	return schemautil.UniqueAmongActive(ctx, "dictionary_items_dictionary_id_value_unique", "dictionary_items", "dictionary_id", "value")
}
