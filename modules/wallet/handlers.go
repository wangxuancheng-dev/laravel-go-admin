package wallet

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
)

const entryLimit = 100

type entryRow struct {
	ID           int64  `json:"id"`
	Currency     string `json:"currency"`
	Scale        int64  `json:"scale"`
	Kind         string `json:"kind"`
	Amount       int64  `json:"amount"`
	BalanceAfter int64  `json:"balance_after"`
	Note         string `json:"note"`
	Ref          string `json:"ref"`
	CreatedAt    string `json:"created_at"`
}

// Index shows the balance per currency and the latest ledger entries.
func Index(r *web.Request) *web.Response {
	accounts, rows, err := loadLedger(r)
	if err != nil {
		return web.Fail(err)
	}
	deposits, err := depositRowsForTenant(r, 50)
	if err != nil {
		return web.Fail(err)
	}
	withdrawals, err := withdrawalRowsForTenant(r, 50)
	if err != nil {
		return web.Fail(err)
	}
	canManage := tenancy.From(r).Tenant != nil && authz.Can(r, "wallet.manage")
	return inertia.Render("admin/wallet/Index", inertia.Props{
		"accounts":            accounts,
		"entries":             rows,
		"deposits":            deposits,
		"withdrawals":         withdrawals,
		"can_top_up":          topUpAvailable(r),
		"can_request_deposit": canManage,
		"can_withdraw":        canManage && len(accounts) > 0,
	})
}

// topUpAvailable is true when the workspace has a payment channel installed,
// since a top-up is a collect through the public pay page.
func topUpAvailable(r *web.Request) bool {
	for _, p := range module.PaymentProviders() {
		if p.Checkout != nil && p.Name != "stripe" {
			return true
		}
	}
	return false
}
