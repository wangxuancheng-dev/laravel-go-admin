package migrations

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

// addSoftDeletesIfMissing backfills deleted_at (and active-only unique indexes)
// on tables whose create_* migrations gained SoftDeletes after some databases
// had already run them.
func addSoftDeletesIfMissing(ctx context.Context) error {
	for _, table := range []string{
		"users", "roles", "articles", "media_files", "dictionaries", "dictionary_items",
	} {
		exists, err := schema.HasTable(ctx, table)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if err := ensureSoftDeletes(ctx, table); err != nil {
			return err
		}
	}
	for _, index := range []struct {
		name    string
		table   string
		columns []string
	}{
		{"users_email_unique", "users", []string{"email"}},
		{"users_provider_provider_id_unique", "users", []string{"provider", "provider_id"}},
		{"roles_slug_unique", "roles", []string{"slug"}},
		{"articles_slug_unique", "articles", []string{"slug"}},
		{"dictionaries_code_unique", "dictionaries", []string{"code"}},
		{"dictionary_items_dictionary_id_value_unique", "dictionary_items", []string{"dictionary_id", "value"}},
	} {
		exists, err := schema.HasTable(ctx, index.table)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		// Older DBs may already have a full unique index under this name from
		// the original create_* migration; replace it with the partial one.
		if err := schemautil.EnsureUniqueAmongActive(ctx, index.name, index.table, index.columns...); err != nil {
			return err
		}
	}
	return nil
}

func ensureSoftDeletes(ctx context.Context, table string) error {
	ok, err := schema.HasColumn(ctx, table, "deleted_at")
	if err != nil || ok {
		return err
	}
	return schema.Alter(ctx, table, func(t *schema.Blueprint) {
		t.SoftDeletes()
	})
}
