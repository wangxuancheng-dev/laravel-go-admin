package schemautil

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// SearchIndex indexes a column that case-insensitive LIKE searches. Such a
// search can't use a plain index on Postgres (it runs ilike), so there it gets
// a pg_trgm GIN index, which serves ilike prefixes and substrings alike.
// Other databases get a plain index, named as schema's Index would name it.
func SearchIndex(ctx context.Context, table, column string) error {
	conn := db.From(ctx)
	if conn.Dialect() != db.Postgres {
		_, err := db.Exec(ctx, fmt.Sprintf("create index %s_%s_index on %s (%s)", table, column, table, column))
		return err
	}
	if _, err := db.Exec(ctx, "create extension if not exists pg_trgm"); err != nil {
		return err
	}
	_, err := db.Exec(ctx, fmt.Sprintf("create index %s_%s_trgm on %s using gin (%s gin_trgm_ops)", table, column, table, column))
	return err
}
