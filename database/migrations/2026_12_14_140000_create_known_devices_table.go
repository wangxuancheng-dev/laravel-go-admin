package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createKnownDevicesTable remembers each browser a user has signed in on, by
// the hash of a long-lived cookie, so a sign-in from any other browser can be
// reported to them. Unlike user_sessions, a row outlives signing out.
func createKnownDevicesTable(ctx context.Context) error {
	if err := schema.Create(ctx, "known_devices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("token_hash").Length(64)
		table.Timestamp("last_seen_at").Index()
		table.Timestamps()
		table.Unique("user_id", "token_hash")
	}); err != nil {
		return err
	}
	return schema.Alter(ctx, "user_sessions", func(table *schema.Blueprint) {
		table.ForeignID("known_device_id").Nullable().Constrained().NullOnDelete()
		table.Index("known_device_id")
	})
}
