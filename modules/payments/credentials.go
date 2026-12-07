package payments

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

func CredentialIndex(r *web.Request) *web.Response {
	rows, err := model.Query[Credential]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	type row struct {
		ID       int64       `json:"id"`
		Name     string      `json:"name"`
		Provider string      `json:"provider"`
		Currency string      `json:"currency"`
		Status   string      `json:"status"`
		Gateway  string      `json:"gateway"`
		Merchant string      `json:"merchant_sn"`
		Extras   []ParamPair `json:"extras"`
	}
	out := make([]row, 0, len(rows))
	for _, c := range rows {
		cfg, err := OpenConfig(r, c.Config)
		if err != nil {
			return web.Fail(err)
		}
		extras := CredentialConfig{}
		for k, v := range cfg {
			switch k {
			case "merchant_sn", "api_secret", "gateway":
				continue
			default:
				extras[k] = v
			}
		}
		out = append(out, row{
			ID: c.ID, Name: c.Name, Provider: c.Provider, Currency: c.Currency, Status: c.Status,
			Gateway: cfg["gateway"], Merchant: cfg["merchant_sn"], Extras: mapToPairs(extras),
		})
	}
	providers := RegisteredProviders()
	if providers == nil {
		providers = []ProviderOption{}
	}
	return inertia.Render("admin/payments/Credentials", inertia.Props{
		"credentials": out,
		"providers":   providers,
	})
}

type credentialForm struct {
	Name       string      `json:"name"`
	Provider   string      `json:"provider" transform:"lowercase"`
	Currency   string      `json:"currency" transform:"uppercase"`
	MerchantSn string      `json:"merchant_sn"`
	APISecret  string      `json:"api_secret"`
	Gateway    string      `json:"gateway"`
	Extras     []ParamPair `json:"extras"`
	Status     string      `json:"status" transform:"lowercase"`
}

func (f *credentialForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Provider, rule.Required, rule.Func(providerOK)),
		rule.Field(&f.Currency, rule.Max(8)),
		rule.Field(&f.Status, rule.In(CredentialActive, CredentialDisabled, "")),
	)
}

func providerOK(ctx context.Context, field validation.Field) error {
	if knownProvider(field.String()) {
		return nil
	}
	return field.Fail("Unknown payment provider")
}

func CredentialStore(r *web.Request) *web.Response {
	form, err := r.Validate[credentialForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Status == "" {
		form.Status = CredentialActive
	}
	sealed, err := sealForm(r, form, nil)
	if err != nil {
		return web.Fail(err)
	}
	cred := Credential{
		Name: form.Name, Provider: form.Provider, Currency: form.Currency,
		Config: sealed, Status: form.Status,
	}
	if err := model.Create(r, &cred); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Credential created.")
	return web.Redirect(tenancyPath(r, "/payments/credentials"))
}

func CredentialUpdate(r *web.Request) *web.Response {
	cred, err := model.FromRoute[Credential](r, "credential")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[credentialForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Status == "" {
		form.Status = cred.Status
	}
	existing, err := OpenConfig(r, cred.Config)
	if err != nil {
		return web.Fail(err)
	}
	sealed, err := sealForm(r, form, existing)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &cred, db.Values{
		"name": form.Name, "provider": form.Provider, "currency": form.Currency,
		"status": form.Status, "config": sealed,
	}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Credential updated.")
	return web.Redirect(tenancyPath(r, "/payments/credentials"))
}

func CredentialDestroy(r *web.Request) *web.Response {
	cred, err := model.FromRoute[Credential](r, "credential")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &cred); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Credential deleted.")
	return web.Redirect(tenancyPath(r, "/payments/credentials"))
}

func sealForm(ctx context.Context, form credentialForm, existing CredentialConfig) (string, error) {
	cfg := CredentialConfig{}
	for k, v := range existing {
		cfg[k] = v
	}
	if form.MerchantSn != "" {
		cfg["merchant_sn"] = form.MerchantSn
	}
	if form.APISecret != "" {
		cfg["api_secret"] = form.APISecret
	}
	if strings.TrimSpace(form.Gateway) != "" {
		cfg["gateway"] = strings.TrimSpace(form.Gateway)
	}
	// Replace extras: drop previous non-core keys, then apply form extras.
	for k := range cfg {
		switch k {
		case "merchant_sn", "api_secret", "gateway":
		default:
			delete(cfg, k)
		}
	}
	for k, v := range pairsToMap(form.Extras) {
		cfg[k] = v
	}
	return SealConfig(ctx, cfg)
}
