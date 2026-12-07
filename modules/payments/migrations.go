package payments

import (
	"context"

	"go.laravel.com/schema"
)

func createPaymentsTable(ctx context.Context) error {
	return schema.Create(ctx, "payments", func(table *schema.Blueprint) {
		table.ID()
		table.String("provider")
		table.String("provider_ref").Nullable()
		table.String("status").Default(StatusPending)
		table.String("source")
		table.String("source_id")
		table.BigInteger("amount").Default(0)
		table.String("currency").Default("")
		table.Text("metadata").Default("{}")
		table.String("idempotency_key")
		table.Timestamp("paid_at").Nullable()
		table.Timestamps()

		table.Unique("idempotency_key")
		table.Index("provider", "provider_ref")
		table.Index("source", "source_id")
		table.Index("status")
	})
}
