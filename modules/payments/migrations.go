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
		table.BigInteger("amount_scale").Default(0)
		table.String("currency").Default("")
		table.Text("metadata").Default("{}")
		table.String("idempotency_key")
		table.Timestamp("paid_at").Nullable()
		table.Timestamp("billing_applied_at").Nullable()
		table.Boolean("hooks_due").Default(false)
		table.Timestamps()

		table.Unique("idempotency_key")
		table.Index("provider", "provider_ref")
		table.Index("source", "source_id")
		table.Index("status")
		table.Index("hooks_due")
	})
}

func createPaymentRefundsTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_refunds", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("payment_id").Constrained().RestrictOnDelete()
		table.BigInteger("amount").Default(0)
		table.String("currency").Default("")
		table.String("mode")
		table.String("status").Default(RefundPending)
		table.String("provider_ref").Nullable()
		table.Text("reason").Default("")
		table.Text("error").Default("")
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Boolean("hooks_due").Default(false)
		table.Timestamps()

		table.Index("payment_id")
		table.Index("user_id")
		table.Index("status")
		table.Index("hooks_due")
	})
}

func createPayoutsTable(ctx context.Context) error {
	return schema.Create(ctx, "payouts", func(table *schema.Blueprint) {
		table.ID()
		table.String("provider")
		table.String("provider_ref").Nullable()
		table.String("status").Default(PayoutPending)
		table.String("source")
		table.String("source_id")
		table.BigInteger("amount").Default(0)
		table.BigInteger("amount_scale").Default(0)
		table.String("currency").Default("")
		table.Text("metadata").Default("{}")
		table.String("idempotency_key")
		table.Timestamp("finished_at").Nullable()
		table.Boolean("hooks_due").Default(false)
		table.Timestamps()

		table.Unique("idempotency_key")
		table.Index("provider", "provider_ref")
		table.Index("source", "source_id")
		table.Index("status")
		table.Index("hooks_due")
	})
}

func createPaymentCredentialsTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_credentials", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("provider")
		table.String("currency").Default("")
		table.Text("config")
		table.String("status").Default(CredentialActive)
		table.Timestamps()

		table.Index("provider")
		table.Index("status")
	})
}

func createPaymentProductsTable(ctx context.Context) error {
	return schema.Create(ctx, "payment_products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("provider")
		table.ForeignID("credential_id").References("payment_credentials").RestrictOnDelete()
		table.String("direction")
		table.String("currency")
		table.String("pay_method").Default("")
		table.String("account_type").Default("")
		table.String("scope_use").Default(ScopeBoth)
		table.BigInteger("amount_scale").Default(0)
		table.Text("params").Default("{}")
		table.Boolean("requires_bank").Default(false)
		table.BigInteger("min_amount").Default(0)
		table.BigInteger("max_amount").Default(0)
		table.String("status").Default(ProductActive)
		table.Boolean("used").Default(false)
		table.Timestamps()

		table.Index("credential_id")
		table.Index("provider", "direction")
		table.Index("status")
		table.Index("scope_use")
	})
}

func createCollectMethodsTable(ctx context.Context) error {
	return schema.Create(ctx, "collect_methods", func(table *schema.Blueprint) {
		table.ID()
		table.String("source")
		table.BigInteger("source_id")
		table.String("name").Default("")
		table.Boolean("enabled").Default(true)
		table.Integer("sort_order").Default(0)
		table.Timestamps()

		table.Unique("source", "source_id")
		table.Index("enabled")
	})
}

func createTenantPaymentProductsTable(ctx context.Context) error {
	return schema.Create(ctx, "tenant_payment_products", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Constrained().CascadeOnDelete()
		table.ForeignID("payment_product_id").Constrained().CascadeOnDelete()
		table.Boolean("enabled").Default(true)
		table.Timestamps()

		table.Unique("tenant_id", "payment_product_id")
		table.Index("payment_product_id")
	})
}
