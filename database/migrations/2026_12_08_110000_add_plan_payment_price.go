package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addPlanPaymentPrice prices a plan for payment products (billing renewals
// that are not Stripe subscriptions): an amount in whole currency units, its
// currency, and how many days one payment extends the plan.
func addPlanPaymentPrice(ctx context.Context) error {
	return schema.Alter(ctx, "plans", func(table *schema.Blueprint) {
		table.BigInteger("pay_amount").Default(0)
		table.String("pay_currency").Default("")
		table.Integer("pay_days").Default(30)
	})
}
