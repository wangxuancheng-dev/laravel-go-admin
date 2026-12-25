package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebhookDeliveriesTable(ctx context.Context) error {
	return schema.Create(ctx, "webhook_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("webhook_endpoint_id").Constrained().CascadeOnDelete()
		table.String("event")
		table.Text("payload")
		table.String("status")
		table.Integer("attempt").Default(1)
		table.Integer("response_status").Nullable()
		table.Text("error").Nullable()
		table.Timestamps()
		table.Index("webhook_endpoint_id", "created_at")
		table.Index("status")
		table.Index("created_at")
	})
}
