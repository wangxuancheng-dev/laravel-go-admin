package queryutil

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// EscapeLike escapes \, %, and _ so user search terms stay literal in LIKE patterns.
func EscapeLike(value string) string {
	return strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

// WhereStartsWith keeps rows where any of columns starts with term, ignoring
// case, written so each database can answer from an index: Postgres runs
// ilike, which a trigram index (schemautil.SearchIndex) serves; MySQL and
// MariaDB get a plain like, since their collations already ignore case and
// the lower() the builder would add hides the column's index.
func WhereStartsWith[T any](ctx context.Context, query *model.Builder[T], term string, columns ...string) *model.Builder[T] {
	pattern := EscapeLike(term) + "%"
	dialect := db.From(ctx).Dialect()
	plain := dialect == db.MySQL || dialect == db.MariaDB
	return query.WhereGroup(func(q *model.Builder[T]) *model.Builder[T] {
		for i, column := range columns {
			switch {
			case plain && i == 0:
				q = q.WhereRaw(column+" like ?", pattern)
			case plain:
				q = q.OrWhereRaw(column+" like ?", pattern)
			case i == 0:
				q = q.WhereLike(column, pattern, false)
			default:
				q = q.OrWhereLike(column, pattern, false)
			}
		}
		return q
	})
}
