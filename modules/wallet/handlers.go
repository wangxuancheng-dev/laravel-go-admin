package wallet

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/media"
	"app/modules/payments"
	"app/modules/privacy"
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
	policy := privacy.For(r)
	if policy.Account {
		for i := range withdrawals {
			withdrawals[i].mask()
		}
	}
	canManage := tenancy.From(r).Tenant != nil && authz.Can(r, "wallet.manage")
	props := inertia.Props{
		"accounts":            accounts,
		"entries":             rows,
		"deposits":            deposits,
		"withdrawals":         withdrawals,
		"can_top_up":          topUpAvailable(r),
		"pay_url":             tenancy.VisitorURL(r, "/pay"),
		"can_request_deposit": canManage,
		"can_withdraw":        canManage && len(accounts) > 0,
	}
	if canManage {
		payouts, err := model.Query[PayoutAccount]().OrderBy("currency").OrderByDesc("is_default").OrderBy("label").OrderBy("id").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for i := range payouts {
			payouts[i].AccountNo.Value = policy.MaskAccount(payouts[i].AccountNo.Value)
		}
		limits, err := model.Query[AmountLimit]().OrderBy("currency").OrderBy("scale").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		props["payout_accounts"], props["limits"], props["banks"] = payouts, limits, payments.Banks()
		props["private_proof"] = media.Protected(r)
	}
	return inertia.Render("admin/wallet/Index", props)
}

// topUpAvailable is true when the workspace has a payment channel installed,
// since a top-up is a collect through the public pay page.
func topUpAvailable(r *web.Request) bool {
	if tenancy.Enabled(r) { // only what the platform collects tops up a workspace
		n, err := model.Query[payments.CollectMethod]().
			Where("source", "=", payments.CollectSourcePlatform).Where("enabled", "=", true).Count(r)
		return err == nil && n > 0
	}
	for _, p := range module.PaymentProviders() {
		if p.Checkout != nil && p.Name != "stripe" {
			return true
		}
	}
	return false
}
