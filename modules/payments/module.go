package payments

import (
	"go.laravel.com/db"

	"app/internal/module"
)

// Module is the foundation payment core. Provider plugins register with
// module.PaymentProviders; feature modules call Create / Portal / CustomerURL.
// The payments table is a tenant migration so every database has it: the
// platform DB (All includes Tenant) for billing, and each tenant DB for
// later shop / top-up charges.
var Module = module.Module{
	Name: "payments",
	Tenant: module.Console{
		Migrations: []db.Migration{
			{Name: "2026_03_07_100000_create_payments_table", Run: createPaymentsTable},
		},
	},
}
