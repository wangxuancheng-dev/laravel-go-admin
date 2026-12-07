package orders

import (
	"context"

	"go.laravel.com/schema"
)

func createOrdersTable(ctx context.Context) error {
	return schema.Create(ctx, "storefront_orders", func(table *schema.Blueprint) {
		table.ID()
		table.String("number").Unique()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.BigInteger("amount").Default(0)
		table.String("currency").Default("")
		table.String("status").Default(StatusPending)
		table.Text("product").Default("{}")
		table.Text("metadata").Default("{}")
		table.BigInteger("payment_id").Nullable()
		table.Timestamp("paid_at").Nullable()
		table.Timestamps()

		table.Index("status", "id")
		table.Index("user_id")
		table.Index("payment_id")
	})
}
