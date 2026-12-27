package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebhookEndpointsTable(ctx context.Context) error {
	return schema.Create(ctx, "webhook_endpoints", func(table *schema.Blueprint) {
		table.ID()
		table.String("url").Length(500)
		table.Text("secret") // encrypted
		table.String("events").Default("*")
		table.Boolean("active").Default(true)
		table.Timestamps()
	})
}
