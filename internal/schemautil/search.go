package schemautil

import (
	"context"
	"fmt"
	"log/slog"

	"go.laravel.com/db"
)

// SearchIndex indexes a column that case-insensitive LIKE searches. Such a
// search can't use a plain index on Postgres (it runs ilike), so there it gets
// a pg_trgm GIN index (TrigramIndex). Other databases, and a Postgres server
// without pg_trgm, get a plain index, named as schema's Index would name it.
func SearchIndex(ctx context.Context, table, column string) error {
	if made, err := TrigramIndex(ctx, table, column); made || err != nil {
		return err
	}
	_, err := db.Exec(ctx, fmt.Sprintf("create index %s_%s_index on %s (%s)", table, column, table, column))
	return err
}

// TrigramIndex gives a column a pg_trgm GIN index on Postgres, which serves
// ilike prefixes and substrings alike, and reports whether it made one. It
// does nothing elsewhere: use it alone for a column that already has a plain
// index, such as a unique slug.
//
// A Postgres server without pg_trgm, or a role that may not create it, gets
// no index and a warning in the log: searches still work, only slower on large
// tables. The attempt runs in a savepoint, so its failure doesn't abort the
// migration.
func TrigramIndex(ctx context.Context, table, column string) (bool, error) {
	if db.From(ctx).Dialect() != db.Postgres {
		return false, nil
	}
	err := db.Transaction(ctx, func(tx context.Context) error {
		if _, err := db.Exec(tx, "create extension if not exists pg_trgm"); err != nil {
			return err
		}
		_, err := db.Exec(tx, fmt.Sprintf("create index %s_%s_trgm on %s using gin (%s gin_trgm_ops)", table, column, table, column))
		return err
	})
	if err != nil {
		slog.WarnContext(ctx, "pg_trgm is unavailable; searches on this column will scan the table.",
			"table", table, "column", column, "error", err)
		return false, nil
	}
	return true, nil
}
