package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addUserDisplayPreferences keeps the theme, accent colour and timezone a user
// picks in the header, so they follow them to another browser. Null means not
// chosen: the browser's own setting, the workspace colour or the workspace zone.
func addUserDisplayPreferences(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("theme").Length(10).Nullable()
		table.String("accent").Length(20).Nullable()
		table.String("timezone").Length(64).Nullable()
	})
}
