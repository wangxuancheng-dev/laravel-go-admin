package wallet

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/modules/approvals"
)

// TenantShow shows one tenant's wallet balances and recent entries for platform ops.
func TenantShow(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	accounts := []Account{}
	rows := []entryRow{}
	if tenant.IsServing() {
		ctx, enterErr := tenancy.Enter(r, tenant)
		if enterErr != nil {
			i18n.Flash(r, "error", "Could not open the tenant database.")
			return web.Redirect(tenancy.Path(r, "/tenants/"+strconv.FormatInt(tenant.ID, 10)))
		}
		var listErr error
		accounts, rows, listErr = loadLedger(ctx)
		if listErr != nil {
			return web.Fail(listErr)
		}
	}
	deposits, err := model.Query[DepositRequest]().
		Where("tenant_id", "=", tenant.ID).
		OrderByDesc("id").
		Limit(50).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	withdrawals, err := model.Query[WithdrawalRequest]().
		Where("tenant_id", "=", tenant.ID).
		OrderByDesc("id").
		Limit(50).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/tenants/Wallet", inertia.Props{
		"tenant":      map[string]any{"id": tenant.ID, "code": tenant.Code, "name": tenant.Name, "status": tenant.Status},
		"accounts":    accounts,
		"entries":     rows,
		"deposits":    deposits,
		"withdrawals": withdrawals,
		"serving":     tenant.IsServing(),
	})
}

type adjustForm struct {
	Kind     string `json:"kind"`
	Currency string `json:"currency"`
	Scale    int64  `json:"scale"`
	Amount   int64  `json:"amount"`
	Reason   string `json:"reason"`
}

func (f *adjustForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.Required, rule.In(KindCredit, KindDebit)),
		rule.Field(&f.Currency, rule.Required, rule.Max(16)),
		rule.Field(&f.Scale, rule.Min(1)),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

func (f adjustForm) input(actor, key string) AdjustInput {
	return AdjustInput{
		Kind: f.Kind, Currency: f.Currency, Scale: f.Scale,
		Amount: f.Amount, Reason: f.Reason, Actor: actor, Key: key,
	}
}

// TenantAdjustStore posts a manual credit or debit on the tenant's wallet.
func TenantAdjustStore(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	path := tenancy.Path(r, "/tenants/"+strconv.FormatInt(tenant.ID, 10)+"/wallet")
	if !tenant.IsServing() {
		i18n.Flash(r, "error", "Tenant wallet is only available while the tenant is ready.")
		return web.Redirect(path)
	}
	form, err := r.Validate[adjustForm]()
	if err != nil {
		return web.Fail(err)
	}
	held, err := approvals.Hold(r, approvals.Approval{
		Action: actionAdjust, Summary: adjustSummary(tenant, form), Reason: form.Reason, Href: path,
	}, adjustPayload{TenantID: tenant.ID, Form: form})
	if err != nil {
		return web.Fail(err)
	}
	if held {
		i18n.Flash(r, "status", "Sent for approval by someone else.")
		return web.Redirect(path)
	}
	ctx, err := tenancy.Enter(r, tenant)
	if err != nil {
		i18n.Flash(r, "error", "Could not open the tenant database.")
		return web.Redirect(path)
	}
	actor := ""
	if user := authz.User(r); user != nil {
		actor = strings.TrimSpace(user.Email)
		if actor == "" {
			actor = strings.TrimSpace(user.Name)
		}
	}
	if _, err := Adjust(ctx, form.input(actor, "")); err != nil {
		return web.Fail(balanceError(err))
	}
	i18n.Flash(r, "status", "Wallet adjusted.")
	return web.Redirect(path)
}

func loadLedger(ctx context.Context) ([]Account, []entryRow, error) {
	accounts, err := model.Query[Account]().OrderBy("currency").OrderBy("scale").Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[int64]Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	entries, err := model.Query[Entry]().OrderByDesc("id").Limit(entryLimit).Get(ctx)
	if err != nil {
		return nil, nil, err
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
	return accounts, rows, nil
}
