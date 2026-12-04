package migrations

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

// replaceFullUniqueIndexesAmongActive rewrites soft-delete unique indexes that
// an earlier add_soft_deletes_if_missing run may have left as full uniques when
// the create_* migration already registered the same index name.
func replaceFullUniqueIndexesAmongActive(ctx context.Context) error {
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
		if err := schemautil.EnsureUniqueAmongActive(ctx, index.name, index.table, index.columns...); err != nil {
			return err
		}
	}
	return nil
}
