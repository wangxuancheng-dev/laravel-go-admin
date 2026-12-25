package schemautil

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

// Unique creates a plain unique index that covers every row, including
// soft-deleted ones (user emails stay reserved in the trash).
func Unique(ctx context.Context, name, table string, columns ...string) error {
	_, err := db.Exec(ctx, fmt.Sprintf(
		"create unique index %s on %s (%s)",
		name, table, strings.Join(columns, ", "),
	))
	return err
}

// UniqueAmongActive creates a unique index that ignores soft-deleted rows.
// Postgres and SQLite use a partial index; MySQL and MariaDB use a functional
// unique index that is NULL when deleted_at is set (NULLs don't conflict).
func UniqueAmongActive(ctx context.Context, name, table string, columns ...string) error {
	_, err := db.Exec(ctx, createUniqueAmongActive(db.From(ctx).Dialect(), name, table, columns...))
	return err
}

func createUniqueAmongActive(dialect db.Dialect, name, table string, columns ...string) string {
	switch dialect {
	case db.Postgres, db.SQLite:
		return fmt.Sprintf(
			"create unique index %s on %s (%s) where deleted_at is null",
			name, table, strings.Join(columns, ", "),
		)
	case db.MySQL, db.MariaDB:
		parts := make([]string, len(columns))
		for i, column := range columns {
			parts[i] = fmt.Sprintf("(case when deleted_at is null then %s end)", column)
		}
		return fmt.Sprintf("create unique index %s on %s (%s)", name, table, strings.Join(parts, ", "))
	default:
		return fmt.Sprintf("create unique index %s on %s (%s)", name, table, strings.Join(columns, ", "))
	}
}
