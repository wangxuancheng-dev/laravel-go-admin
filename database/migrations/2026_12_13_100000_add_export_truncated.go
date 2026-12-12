package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addExportTruncated records that an export stopped at its row limit, so the
// file isn't taken for every matching row.
func addExportTruncated(ctx context.Context) error {
	return schema.Alter(ctx, "exports", func(table *schema.Blueprint) {
		table.Boolean("truncated").Default(false)
	})
}
