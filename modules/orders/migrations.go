package orders

import (
	"context"

	"go.laravel.com/schema"
)

func createOrdersTable(ctx context.Context) error {
	return schema.Create(ctx, "orders", func(table *schema.Blueprint) {
		table.ID()
		table.String("number").Unique()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		// member_id is nullable without an FK: members may migrate after orders.
		table.BigInteger("member_id").Nullable()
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
		table.Index("member_id")
		table.Index("payment_id")
	})
}

func addOrderMemberID(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "orders", "member_id")
	if err != nil || has {
		return err
	}
	return schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.BigInteger("member_id").Nullable()
		table.Index("member_id")
	})
}
