package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addNotificationHref lets an in-app notice link to a console path (e.g. an
// announcement's show page) when the body is only an excerpt.
func addNotificationHref(ctx context.Context) error {
	return schema.Alter(ctx, "notifications", func(table *schema.Blueprint) {
		table.String("href").Nullable()
	})
}
