package wallet

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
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
	accounts, err := model.Query[Account]().OrderBy("currency").OrderBy("scale").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	byID := make(map[int64]Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	entries, err := model.Query[Entry]().OrderByDesc("id").Limit(entryLimit).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]entryRow, 0, len(entries))
	for _, e := range entries {
		a := byID[e.AccountID]
		rows = append(rows, entryRow{
			ID: e.ID, Currency: a.Currency, Scale: a.Scale, Kind: e.Kind, Amount: e.Amount,
			BalanceAfter: e.BalanceAfter, Note: e.Note, Ref: e.Ref,
			CreatedAt: e.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return inertia.Render("admin/wallet/Index", inertia.Props{
		"accounts":   accounts,
		"entries":    rows,
		"can_top_up": topUpAvailable(r),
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
