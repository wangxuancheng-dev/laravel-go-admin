package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addPlanPayPeriodUnit stores whether pay_days means calendar days, months,
// quarters, or years so renewals can use real calendar periods.
func addPlanPayPeriodUnit(ctx context.Context) error {
	return schema.Alter(ctx, "plans", func(table *schema.Blueprint) {
		table.String("pay_period_unit").Default("day")
	})
}
