package payments

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/queryutil"
)

type ProductIndexQuery struct {
	Q         string `json:"q"`
	Provider  string `json:"provider" transform:"lowercase"`
	Direction string `json:"direction" transform:"lowercase"`
	ScopeUse  string `json:"scope_use" transform:"lowercase"`
	Status    string `json:"status" transform:"lowercase"`
	Currency  string `json:"currency" transform:"uppercase"`
}

func (q *ProductIndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Provider, rule.Max(40), rule.Func(optionalProviderOK)),
		rule.Field(&q.Direction, rule.In("", DirectionCollect, DirectionPayout)),
		rule.Field(&q.ScopeUse, rule.In("", ScopeBilling, ScopeCollect, ScopeBoth)),
		rule.Field(&q.Status, rule.In("", ProductActive, ProductDisabled)),
		rule.Field(&q.Currency, rule.Func(optionalCurrencyOK)),
	)
}

func ProductIndex(r *web.Request) *web.Response {
	q, err := r.Query[ProductIndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	query := model.Query[Product]().OrderBy("id")
	term := strings.TrimSpace(q.Q)
	if term != "" {
		query = queryutil.WhereStartsWith(r, query, term, "name")
	}
	if q.Provider != "" {
		query = query.Where("provider", "=", q.Provider)
	}
	if q.Direction != "" {
		query = query.Where("direction", "=", q.Direction)
	}
	if q.ScopeUse != "" {
		query = query.Where("scope_use", "=", q.ScopeUse)
	}
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	if q.Currency != "" {
		query = query.Where("currency", "=", q.Currency)
	}
	rows, err := query.Get(r)
	if err != nil {
		return web.Fail(err)
	}
	creds, err := model.Query[Credential]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	type credOpt struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Provider string `json:"provider"`
	}
	opts := make([]credOpt, 0, len(creds))
	for _, c := range creds {
		opts = append(opts, credOpt{ID: c.ID, Name: c.Name, Provider: c.Provider})
	}
	type productDTO struct {
		ID           int64       `json:"id"`
		Name         string      `json:"name"`
		Provider     string      `json:"provider"`
		CredentialID int64       `json:"credential_id"`
		Direction    string      `json:"direction"`
		Currency     string      `json:"currency"`
		PayMethod    string      `json:"pay_method"`
		AccountType  string      `json:"account_type"`
		ScopeUse     string      `json:"scope_use"`
		AmountScale  int64       `json:"amount_scale"`
		MinAmount    int64       `json:"min_amount"`
		MaxAmount    int64       `json:"max_amount"`
		RequiresBank bool        `json:"requires_bank"`
		Status       string      `json:"status"`
		ParamPairs   []ParamPair `json:"param_pairs"`
	}
	out := make([]productDTO, 0, len(rows))
	for _, p := range rows {
		out = append(out, productDTO{
			ID: p.ID, Name: p.Name, Provider: p.Provider, CredentialID: p.CredentialID,
			Direction: p.Direction, Currency: p.Currency, PayMethod: p.PayMethod,
			AccountType: p.AccountType, ScopeUse: p.ScopeUse, AmountScale: p.AmountScale,
			MinAmount: p.MinAmount, MaxAmount: p.MaxAmount,
			RequiresBank: p.RequiresBank, Status: p.Status,
			ParamPairs: mapToPairs(DecodeParams(p.Params)),
		})
	}
	providers := RegisteredProviders()
	if providers == nil {
		providers = []ProviderOption{}
	}
	return inertia.Render("admin/payments/Products", inertia.Props{
		"products":    out,
		"credentials": opts,
		"providers":   providers,
		"q":           term,
		"provider":    q.Provider,
		"direction":   q.Direction,
		"scope_use":   q.ScopeUse,
		"status":      q.Status,
		"currency":    q.Currency,
	})
}

type productForm struct {
	Name         string      `json:"name"`
	Provider     string      `json:"provider" transform:"lowercase"`
	CredentialID int64       `json:"credential_id"`
	Direction    string      `json:"direction" transform:"lowercase"`
	Currency     string      `json:"currency" transform:"uppercase"`
	PayMethod    string      `json:"pay_method"`
	AccountType  string      `json:"account_type"`
	ScopeUse     string      `json:"scope_use" transform:"lowercase"`
	AmountScale  int64       `json:"amount_scale"`
	MinAmount    int64       `json:"min_amount"`
	MaxAmount    int64       `json:"max_amount"`
	RequiresBank bool        `json:"requires_bank"`
	Params       []ParamPair `json:"params"`
	Status       string      `json:"status" transform:"lowercase"`
}

func (f *productForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Provider, rule.Required, rule.Func(providerOK)),
		rule.Field(&f.CredentialID, rule.Required),
		rule.Field(&f.Direction, rule.Required, rule.In(DirectionCollect, DirectionPayout)),
		rule.Field(&f.Currency, rule.Required, rule.Func(requiredCurrencyOK)),
		rule.Field(&f.MinAmount, rule.Min(0)),
		rule.Field(&f.MaxAmount, rule.Min(0), rule.When(f.MinAmount > 0 && f.MaxAmount > 0, rule.GTE(&f.MinAmount))),
		rule.Field(&f.ScopeUse, rule.In(ScopeBilling, ScopeCollect, ScopeBoth, "")),
		rule.Field(&f.Status, rule.In(ProductActive, ProductDisabled, "")),
	)
}

func ProductStore(r *web.Request) *web.Response {
	form, err := r.Validate[productForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := alignProductForm(r, &form); err != nil {
		return web.Fail(err)
	}
	if form.ScopeUse == "" {
		form.ScopeUse = ScopeBoth
	}
	if form.Status == "" {
		form.Status = ProductActive
	}
	if form.AmountScale <= 0 {
		form.AmountScale = DefaultAmountScale(form.Provider)
	}
	p := Product{
		Name: form.Name, Provider: form.Provider, CredentialID: form.CredentialID,
		Direction: form.Direction, Currency: form.Currency, PayMethod: form.PayMethod,
		AccountType: form.AccountType, ScopeUse: form.ScopeUse, AmountScale: form.AmountScale,
		MinAmount: form.MinAmount, MaxAmount: form.MaxAmount,
		Params: EncodeParams(pairsToMap(form.Params)), RequiresBank: form.RequiresBank,
		Status: form.Status,
	}
	if err := model.Create(r, &p); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Product created.")
	return web.Redirect(tenancyPath(r, "/payments/products"))
}

func ProductUpdate(r *web.Request) *web.Response {
	product, err := model.FromRoute[Product](r, "product")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[productForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := alignProductForm(r, &form); err != nil {
		return web.Fail(err)
	}
	if form.ScopeUse == "" {
		form.ScopeUse = product.ScopeUse
	}
	if form.Status == "" {
		form.Status = product.Status
	}
	if form.AmountScale <= 0 {
		form.AmountScale = product.AmountScale
	}
	if err := model.Update(r, &product, db.Values{
		"name": form.Name, "provider": form.Provider, "credential_id": form.CredentialID,
		"direction": form.Direction, "currency": form.Currency, "pay_method": form.PayMethod,
		"account_type": form.AccountType, "scope_use": form.ScopeUse, "amount_scale": form.AmountScale,
		"min_amount": form.MinAmount, "max_amount": form.MaxAmount,
		"params": EncodeParams(pairsToMap(form.Params)), "requires_bank": form.RequiresBank,
		"status": form.Status,
	}); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Product updated.")
	return web.Redirect(tenancyPath(r, "/payments/products"))
}

// alignProductForm forces provider from the credential and checks currency /
// direction capabilities so products cannot drift from their channel config.
func alignProductForm(ctx context.Context, form *productForm) error {
	cred, err := model.Find[Credential](ctx, form.CredentialID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(cred.Provider, form.Provider) {
		return fmt.Errorf("payments: credential provider %q does not match product %q", cred.Provider, form.Provider)
	}
	form.Provider = strings.ToLower(strings.TrimSpace(cred.Provider))
	if cred.Currency != "" && form.Currency != "" && !strings.EqualFold(cred.Currency, form.Currency) {
		return fmt.Errorf("payments: credential currency %q does not match product %q", cred.Currency, form.Currency)
	}
	if !providerAllowsDirection(form.Provider, form.Direction) {
		return fmt.Errorf("payments: provider %q does not support %s", form.Provider, form.Direction)
	}
	return nil
}

func providerAllowsDirection(provider, direction string) bool {
	p := module.PaymentProviderNamed(provider)
	if p == nil {
		return false
	}
	if len(p.Capabilities) == 0 {
		return true
	}
	return slices.Contains(p.Capabilities, direction)
}

func ProductDestroy(r *web.Request) *web.Response {
	product, err := model.FromRoute[Product](r, "product")
	if err != nil {
		return web.Fail(err)
	}
	n, err := model.Query[Product]().Where("id", "=", product.ID).Where("used", "=", false).Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	if n == 0 {
		i18n.Flash(r, "error", "This product has payments or payouts and can't be deleted. Disable it instead.")
		return web.Redirect(tenancyPath(r, "/payments/products"))
	}
	i18n.Flash(r, "status", "Product deleted.")
	return web.Redirect(tenancyPath(r, "/payments/products"))
}

func BankIndex(r *web.Request) *web.Response {
	return inertia.Render("admin/payments/Banks", inertia.Props{
		"banks": Banks(),
	})
}
