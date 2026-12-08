package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTenantsTable(ctx context.Context) error {
	return schema.Create(ctx, "tenants", func(table *schema.Blueprint) {
		table.ID()
		table.String("code").Unique()
		table.String("name")
		table.String("status").Default("pending")
		table.String("plan").Default("free")
		table.Timestamp("trial_ends_at").Nullable()
		table.Timestamp("plan_expires_at").Nullable()
		table.String("db_driver").Default("sqlite")
		table.Text("database_url")
		table.Timestamp("migrated_at").Nullable()
		table.String("schema_version").Nullable()
		table.String("stripe_customer_id").Nullable()
		table.String("stripe_subscription_id").Nullable()
		table.String("stripe_status").Nullable()
		table.Text("notes").Nullable()
		table.Text("storage_config").Nullable()
		table.Timestamps()

		table.Index("name")
		table.Index("status", "id")
		table.Index("plan", "id")
		table.Index("schema_version", "id")
	})
}
