package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSecurityLogsTable(ctx context.Context) error {
	return schema.Create(ctx, "security_logs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Nullable().References("users").NullOnDelete()
		table.String("email").Nullable()
		table.String("event")
		table.String("ip").Nullable()
		table.Text("user_agent").Nullable()
		table.Text("meta").Nullable()
		table.Timestamps()
		table.Index("event")
		table.Index("created_at")
		table.Index("user_id")
	})
}
