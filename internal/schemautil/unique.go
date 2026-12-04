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

// EnsureUniqueAmongActive replaces any existing index of the same name (such as
// a full unique index from an older create_* migration) with UniqueAmongActive.
func EnsureUniqueAmongActive(ctx context.Context, name, table string, columns ...string) error {
	switch db.From(ctx).Dialect() {
	case db.Postgres:
		if _, err := db.Exec(ctx, fmt.Sprintf("drop index if exists %s", name)); err != nil {
			return err
		}
	case db.SQLite:
		if _, err := db.Exec(ctx, fmt.Sprintf("drop index if exists %s", name)); err != nil {
			return err
		}
	default:
		if _, err := db.Exec(ctx, fmt.Sprintf("drop index %s on %s", name, table)); err != nil {
			// Index may not exist yet.
			_ = err
		}
	}
	return UniqueAmongActive(ctx, name, table, columns...)
}
