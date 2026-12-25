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
func UniqueAmongActive(ctx context.Context, name, table string, columns ...string) error {
	return UniqueWhere(ctx, name, table, "deleted_at is null", columns...)
}

// UniqueWhere creates a unique index over the rows that meet condition, which
// is SQL. Postgres and SQLite use a partial index; MySQL and MariaDB use a
// functional unique index that is NULL for the others (NULLs don't conflict).
func UniqueWhere(ctx context.Context, name, table, condition string, columns ...string) error {
	_, err := db.Exec(ctx, createUniqueWhere(db.From(ctx).Dialect(), name, table, condition, columns...))
	return err
}

func createUniqueWhere(dialect db.Dialect, name, table, condition string, columns ...string) string {
	switch dialect {
	case db.Postgres, db.SQLite:
		return fmt.Sprintf(
			"create unique index %s on %s (%s) where %s",
			name, table, strings.Join(columns, ", "), condition,
		)
	case db.MySQL, db.MariaDB:
		parts := make([]string, len(columns))
		for i, column := range columns {
			parts[i] = fmt.Sprintf("(case when %s then %s end)", condition, column)
		}
		return fmt.Sprintf("create unique index %s on %s (%s)", name, table, strings.Join(parts, ", "))
	default:
		return fmt.Sprintf("create unique index %s on %s (%s)", name, table, strings.Join(columns, ", "))
	}
}
