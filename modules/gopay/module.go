// Package gopay wires the plugins/gopay SDK kit into the app as payment
// providers (paypal, apple). Credentials are per-channel payment credentials.
package gopay

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"

	"app/internal/module"
	gopayplugin "plugins/gopay"
)

var Module = module.Module{
	Name: "gopay",
	Packages: func() []laravel.Package {
		return []laravel.Package{gopayplugin.New()}
	},
	PaymentProviders: []module.PaymentProvider{paypalProvider, appleProvider},
	Platform: module.Console{
		Migrations: []db.Migration{
			{Name: "2026_12_26_100000_create_apple_transactions_table", Run: createAppleTransactionsTable},
		},
	},
}
