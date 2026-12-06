package schemautil

import (
	"context"
	"fmt"
	"log/slog"

	"go.laravel.com/db"
)

// SearchIndex indexes a column that case-insensitive LIKE searches. Such a
// search can't use a plain index on Postgres (it runs ilike), so there it gets
// a pg_trgm GIN index, which serves ilike prefixes and substrings alike.
// Other databases get a plain index, named as schema's Index would name it.
//
// A Postgres server without pg_trgm, or a role that may not create it, gets
// the plain index too: searches still work, only slower on large tables. The
// attempt runs in a savepoint, so its failure doesn't abort the migration.
func SearchIndex(ctx context.Context, table, column string) error {
	plain := fmt.Sprintf("create index %s_%s_index on %s (%s)", table, column, table, column)
	if db.From(ctx).Dialect() != db.Postgres {
		_, err := db.Exec(ctx, plain)
		return err
	}
	err := db.Transaction(ctx, func(tx context.Context) error {
		if _, err := db.Exec(tx, "create extension if not exists pg_trgm"); err != nil {
			return err
		}
		_, err := db.Exec(tx, fmt.Sprintf("create index %s_%s_trgm on %s using gin (%s gin_trgm_ops)", table, column, table, column))
		return err
	})
	if err == nil {
		return nil
	}
	slog.WarnContext(ctx, "pg_trgm is unavailable; searches on this column will scan the table.",
		"table", table, "column", column, "error", err)
	_, err = db.Exec(ctx, plain)
	return err
}
