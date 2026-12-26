// Package wallet keeps the workspace's balance as a ledger fed by the payment
// core: a paid collect credits it, a finished payout or a refund debits it.
// Platform ops can post a manual credit or debit on a tenant's ledger, and
// tenants can request deposits or withdrawals that platform reviews without a
// live payment. It imports the payment core; bootstrap and billing (plan
// renewals that debit the ledger) import it.
package wallet

import (
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"app/authz"
	"app/internal/module"
)

var Module = module.Module{
	Name:      "wallet",
	Listeners: listeners,
	Schedule: []module.ScheduledTask{{
		Name: "credit-approved-deposits", Expression: "Every five minutes", Scope: module.TaskScopePlatform,
		Description: "Credits approved deposits whose approval was cut short before the wallet was credited.",
		Run:         CreditApprovedDeposits, Every: (*schedule.Task).EveryFiveMinutes,
	}},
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
			{Name: "2026_12_26_120000_encrypt_wallet_payout_accounts", Run: encryptPayoutAccounts},
		},
		Routes: tenantRoutes,
	},
	Platform: module.Console{
		Permissions: []module.Permission{
			{Slug: "wallet.view", Name: "View tenant wallets", Group: "Billing", Roles: []string{"viewer"}},
			{Slug: "wallet.manage", Name: "Adjust tenant wallets", Group: "Billing"},
		},
		Menus: []module.MenuItem{
			{Title: "Deposit requests", Href: "/wallet/deposits", Icon: "Wallet", Permission: "wallet.view", Section: "Billing", Order: 716},
			{Title: "Withdrawal requests", Href: "/wallet/withdrawals", Icon: "Wallet", Permission: "wallet.view", Section: "Billing", Order: 717},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_08_130000_create_wallet_deposit_requests_table", Run: createDepositRequestsTable},
			{Name: "2026_12_08_140000_create_wallet_withdrawal_requests_table", Run: createWithdrawalRequestsTable},
			{Name: "2026_12_26_120100_encrypt_wallet_withdrawal_accounts", Run: encryptWithdrawalAccounts},
			{Name: "2026_12_27_120100_add_credit_due_to_wallet_deposit_requests", Run: addDepositCreditDue},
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
		route.Get("/tenants/{tenant}/wallet", TenantShow).Name("platform.tenants.wallet.show")
		route.Get("/wallet/deposits", DepositIndex).Name("platform.wallet.deposits.index")
		route.Get("/wallet/withdrawals", WithdrawalIndex).Name("platform.wallet.withdrawals.index")
		route.Get("/wallet/deposits/{deposit}/proof/{mediaFile}", DepositProof).Name("platform.wallet.deposits.proof")
		route.Get("/wallet/withdrawals/{withdrawal}/proof/{mediaFile}", WithdrawalProof).Name("platform.wallet.withdrawals.proof")
	})
	route.Middleware(authz.Permission{Slug: "wallet.manage"}).Group(func(route *routing.Router) {
		route.Post("/tenants/{tenant}/wallet/adjustments", TenantAdjustStore).Name("platform.tenants.wallet.adjustments.store")
		route.Post("/wallet/deposits/{deposit}/approval", DepositApproveStore).Name("platform.wallet.deposits.approval.store")
		route.Post("/wallet/deposits/{deposit}/rejection", DepositRejectStore).Name("platform.wallet.deposits.rejection.store")
		route.Post("/wallet/withdrawals/{withdrawal}/approval", WithdrawalApproveStore).Name("platform.wallet.withdrawals.approval.store")
		route.Post("/wallet/withdrawals/{withdrawal}/rejection", WithdrawalRejectStore).Name("platform.wallet.withdrawals.rejection.store")
	})
}
