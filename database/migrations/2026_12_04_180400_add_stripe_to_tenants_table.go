package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addStripeToTenantsTable(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "tenants", "stripe_customer_id")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	return schema.Alter(ctx, "tenants", func(table *schema.Blueprint) {
		table.String("stripe_customer_id").Nullable()
		table.String("stripe_subscription_id").Nullable()
		table.String("stripe_status").Nullable()
	})
}
