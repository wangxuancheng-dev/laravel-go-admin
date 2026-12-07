package migrations

import (
	"context"

	"go.laravel.com/db"

	"app/internal/schemautil"
)

// rebuildUniqueAmongActiveIndexes replaces plain MySQL/MariaDB unique indexes
// that reserved soft-deleted keys with functional ones that free those keys.
// Postgres and SQLite already used partial indexes. User emails stay plain-unique
// (including trash); see usersEmailUniqueIncludingTrashed.
func rebuildUniqueAmongActiveIndexes(ctx context.Context) error {
	switch db.From(ctx).Dialect() {
	case db.Postgres, db.SQLite:
		return nil
	}

	for _, index := range []struct {
		name, table string
		columns     []string
	}{
		{"users_provider_provider_id_unique", "users", []string{"provider", "provider_id"}},
		{"roles_slug_unique", "roles", []string{"slug"}},
		{"articles_slug_unique", "articles", []string{"slug"}},
		{"dictionaries_code_unique", "dictionaries", []string{"code"}},
		{"dictionary_items_dictionary_id_value_unique", "dictionary_items", []string{"dictionary_id", "value"}},
	} {
		if err := schemautil.ReplaceUniqueAmongActive(ctx, index.name, index.table, index.columns...); err != nil {
			return err
		}
	}
	return nil
}
