package schemautil

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

// UniqueAmongActive creates a unique index that ignores soft-deleted rows on
// Postgres and SQLite. MySQL and MariaDB have no partial indexes, so they get
// a plain unique index (soft-deleted keys stay reserved there).
func UniqueAmongActive(ctx context.Context, name, table string, columns ...string) error {
	cols := strings.Join(columns, ", ")
	var query string
	switch db.From(ctx).Dialect() {
	case db.Postgres, db.SQLite:
		query = fmt.Sprintf("create unique index %s on %s (%s) where deleted_at is null", name, table, cols)
	default:
		query = fmt.Sprintf("create unique index %s on %s (%s)", name, table, cols)
	}
	_, err := db.Exec(ctx, query)
	return err
}
