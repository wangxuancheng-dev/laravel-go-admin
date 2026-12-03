package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createNotificationPreferencesTable(ctx context.Context) error {
	return schema.Create(ctx, "notification_preferences", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("event")
		table.Boolean("mail").Default(true)
		table.Boolean("in_app").Default(true)
		table.Timestamps()
		table.Unique("user_id", "event")
	})
}
