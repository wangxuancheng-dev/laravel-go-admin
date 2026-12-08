// Package wallet keeps the workspace's balance as a ledger fed by the payment
// core: a paid collect credits it, a finished payout or a refund debits it.
// Platform ops can post a manual credit or debit on a tenant's ledger, and
// tenants can request deposits or withdrawals that platform reviews without a
// live payment. It imports the payment core and nothing imports it but bootstrap.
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
			{Slug: "wallet.manage", Name: "Request wallet deposits and withdrawals", Group: "Billing"},
		},
		Menus: []module.MenuItem{
			{Title: "Wallet", Href: "/wallet", Icon: "Wallet", Permission: "wallet.view", Section: "Billing", Order: 715},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_120000_create_wallet_tables", Run: createWalletTables},
			{Name: "2026_12_08_150000_create_wallet_amount_limits", Run: createAmountLimits},
			{Name: "2026_12_08_151000_create_wallet_payout_accounts", Run: createPayoutAccounts},
		},
		Routes: tenantRoutes,
	},
	Platform: module.Console{
		Permissions: []module.Permission{
			{Slug: "wallet.view", Name: "View tenant wallets", Group: "Billing", Roles: []string{"viewer"}},
			{Slug: "wallet.manage", Name: "Adjust tenant wallets", Group: "Billing"},
		},
		Menus: []module.MenuItem{
			{Title: "Deposit requests", Href: "/platform/wallet/deposits", Icon: "Wallet", Permission: "wallet.view", Section: "Billing", Order: 716},
			{Title: "Withdrawal requests", Href: "/platform/wallet/withdrawals", Icon: "Wallet", Permission: "wallet.view", Section: "Billing", Order: 717},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_130000_create_wallet_deposit_requests_table", Run: createDepositRequestsTable},
			{Name: "2026_12_08_140000_create_wallet_withdrawal_requests_table", Run: createWithdrawalRequestsTable},
			{Name: "2026_12_08_152000_add_wallet_deposit_details", Run: addDepositDetails},
			{Name: "2026_12_08_153000_add_wallet_withdrawal_details", Run: addWithdrawalDetails},
			{Name: "2026_12_08_154000_add_wallet_withdrawal_payout_id", Run: addWithdrawalPayoutID},
		},
		Routes: platformRoutes,
	},
}

func tenantRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "wallet.view"}).
		Get("/wallet", Index).Name("wallet.index")
	route.Middleware(authz.Permission{Slug: "wallet.manage"}).Group(func(route *routing.Router) {
		route.Post("/wallet/limits", LimitStore).Name("wallet.limits.store")
		route.Post("/wallet/accounts", PayoutAccountStore).Name("wallet.accounts.store")
		route.Put("/wallet/accounts/{account}", PayoutAccountUpdate).Name("wallet.accounts.update")
		route.Delete("/wallet/accounts/{account}", PayoutAccountDestroy).Name("wallet.accounts.destroy")
		route.Post("/wallet/deposits", DepositStore).Name("wallet.deposits.store")
		route.Delete("/wallet/deposits/{deposit}", DepositDestroy).Name("wallet.deposits.destroy")
		route.Post("/wallet/withdrawals", WithdrawalStore).Name("wallet.withdrawals.store")
		route.Delete("/wallet/withdrawals/{withdrawal}", WithdrawalDestroy).Name("wallet.withdrawals.destroy")
	})
}

func platformRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "wallet.view"}).Group(func(route *routing.Router) {
		route.Get("/platform/tenants/{tenant}/wallet", TenantShow).Name("platform.tenants.wallet.show")
		route.Get("/platform/wallet/deposits", DepositIndex).Name("platform.wallet.deposits.index")
		route.Get("/platform/wallet/withdrawals", WithdrawalIndex).Name("platform.wallet.withdrawals.index")
		route.Get("/platform/wallet/deposits/{deposit}/proof/{mediaFile}", DepositProof).Name("platform.wallet.deposits.proof")
		route.Get("/platform/wallet/withdrawals/{withdrawal}/proof/{mediaFile}", WithdrawalProof).Name("platform.wallet.withdrawals.proof")
	})
	route.Middleware(authz.Permission{Slug: "wallet.manage"}).Group(func(route *routing.Router) {
		route.Post("/platform/tenants/{tenant}/wallet/adjustments", TenantAdjustStore).Name("platform.tenants.wallet.adjustments.store")
		route.Post("/platform/wallet/deposits/{deposit}/approval", DepositApproveStore).Name("platform.wallet.deposits.approval.store")
		route.Post("/platform/wallet/deposits/{deposit}/rejection", DepositRejectStore).Name("platform.wallet.deposits.rejection.store")
		route.Post("/platform/wallet/withdrawals/{withdrawal}/approval", WithdrawalApproveStore).Name("platform.wallet.withdrawals.approval.store")
		route.Post("/platform/wallet/withdrawals/{withdrawal}/rejection", WithdrawalRejectStore).Name("platform.wallet.withdrawals.rejection.store")
	})
}
