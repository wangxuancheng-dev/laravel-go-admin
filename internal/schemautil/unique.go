package schemautil

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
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

// ReplaceUnique drops name when present and recreates it with [Unique].
func ReplaceUnique(ctx context.Context, name, table string, columns ...string) error {
	ok, err := schema.HasTable(ctx, table)
	if err != nil || !ok {
		return err
	}
	has, err := hasNamedIndex(ctx, table, name)
	if err != nil {
		return err
	}
	if has {
		if err := dropIndex(ctx, name, table); err != nil {
			return err
		}
	}
	return Unique(ctx, name, table, columns...)
}

// UniqueAmongActive creates a unique index that ignores soft-deleted rows.
// Postgres and SQLite use a partial index; MySQL and MariaDB use a functional
// unique index that is NULL when deleted_at is set (NULLs don't conflict).
func UniqueAmongActive(ctx context.Context, name, table string, columns ...string) error {
	_, err := db.Exec(ctx, createUniqueAmongActive(db.From(ctx).Dialect(), name, table, columns...))
	return err
}

// ReplaceUniqueAmongActive drops name when present and recreates it with
// [UniqueAmongActive]. Skips tables that are not in this database.
func ReplaceUniqueAmongActive(ctx context.Context, name, table string, columns ...string) error {
	ok, err := schema.HasTable(ctx, table)
	if err != nil || !ok {
		return err
	}
	has, err := hasNamedIndex(ctx, table, name)
	if err != nil {
		return err
	}
	if has {
		if err := dropIndex(ctx, name, table); err != nil {
			return err
		}
	}
	return UniqueAmongActive(ctx, name, table, columns...)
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

func dropIndex(ctx context.Context, name, table string) error {
	var query string
	switch db.From(ctx).Dialect() {
	case db.Postgres, db.SQLite:
		query = fmt.Sprintf("drop index if exists %s", name)
	default:
		query = fmt.Sprintf("drop index %s on %s", name, table)
	}
	_, err := db.Exec(ctx, query)
	return err
}

// hasNamedIndex avoids schema.HasIndex: MySQL reports NULL column_name for
// functional key parts, and that breaks the framework's index scanner.
func hasNamedIndex(ctx context.Context, table, name string) (bool, error) {
	var query string
	var args []any
	switch db.From(ctx).Dialect() {
	case db.Postgres:
		query = `select exists (
			select 1 from pg_class i
			join pg_index x on x.indexrelid = i.oid
			join pg_class t on t.oid = x.indrelid
			join pg_namespace n on n.oid = t.relnamespace
			where n.nspname = current_schema() and t.relname = $1 and i.relname = $2
		)`
		args = []any{table, name}
	case db.SQLite:
		query = `select exists (select 1 from pragma_index_list(?) where name = ?)`
		args = []any{table, name}
	default:
		query = `select exists (
			select 1 from information_schema.statistics
			where table_schema = database() and table_name = ? and index_name = ?
		)`
		args = []any{table, name}
	}
	n, err := db.SelectOne[int](ctx, query, args...)
	return n == 1, err
}
