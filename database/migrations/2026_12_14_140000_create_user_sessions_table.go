package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createUserSessionsTable lists each signed-in browser of a user, whatever the
// session driver: redis can't look sessions up by user. created_at is when
// the browser signed in.
func createUserSessionsTable(ctx context.Context) error {
	return schema.Create(ctx, "user_sessions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("known_device_id").Nullable().Constrained().NullOnDelete()
		table.String("ip_address").Length(45).Nullable()
		table.Text("user_agent").Nullable()
		table.Timestamp("last_active_at")
		table.Timestamps()
		table.Index("user_id", "last_active_at")
		table.Index("created_at")
		table.Index("known_device_id")
	})
}
