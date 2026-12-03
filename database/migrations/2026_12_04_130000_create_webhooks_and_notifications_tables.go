package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebhookEndpointsTable(ctx context.Context) error {
	return schema.Create(ctx, "webhook_endpoints", func(table *schema.Blueprint) {
		table.ID()
		table.String("url")
		table.String("secret")
		table.String("events").Default("*")
		table.Boolean("active").Default(true)
		table.Timestamps()
	})
}

func createNotificationsTable(ctx context.Context) error {
	return schema.Create(ctx, "notifications", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("type")
		table.String("title")
		table.Text("body")
		table.Timestamp("read_at").Nullable()
		table.Timestamps()
		table.Index("user_id", "read_at")
	})
}
