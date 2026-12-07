// Package wallet keeps the workspace's balance as a ledger fed by the payment
// core: a paid collect credits it, a finished payout or a refund debits it.
// It imports the payment core and nothing imports it but bootstrap.
package wallet

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
)

var Module = module.Module{
	Name:      "wallet",
	Listeners: listeners,
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "wallet.view", Name: "View wallet", Group: "Billing", Roles: []string{"editor"}},
		},
		Menus: []module.MenuItem{
			{Title: "Wallet", Href: "/wallet", Icon: "Wallet", Permission: "wallet.view", Section: "Billing", Order: 715},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_120000_create_wallet_tables", Run: createWalletTables},
		},
		Routes: func(route *routing.Router) {
			route.Middleware(authz.Permission{Slug: "wallet.view"}).
				Get("/wallet", Index).Name("wallet.index")
		},
	},
}
