// Package softdelete marks rows with deleted_at instead of removing them.
// Laravel for Go has SoftDeletes() columns but no automatic query scopes.
package softdelete

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Alive keeps rows that have not been soft-deleted.
func Alive[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNull("deleted_at")
}

// OnlyTrashed keeps rows that have been soft-deleted.
func OnlyTrashed[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNotNull("deleted_at")
}

// Delete sets deleted_at to now instead of removing the row.
func Delete[T any](ctx context.Context, m *T) error {
	return model.Update(ctx, m, db.Values{"deleted_at": date.Now(ctx).UTC()})
}

// Restore clears deleted_at so the row is alive again.
func Restore[T any](ctx context.Context, m *T) error {
	return model.Update(ctx, m, db.Values{"deleted_at": nil})
}

// ForceDelete permanently removes the row.
func ForceDelete[T any](ctx context.Context, m *T) error {
	return model.Delete(ctx, m)
}

// Unique is model.Unique limited to rows that are still alive.
func Unique[T any](column ...string) model.UniqueRule[T] {
	return model.Unique[T](column...).Where("deleted_at", nil)
}

// Exists is model.Exists limited to rows that are still alive.
func Exists[T any](column ...string) model.ExistsRule[T] {
	return model.Exists[T](column...).Where("deleted_at", nil)
}
