package payments

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/safeurl"
)

func CredentialIndex(r *web.Request) *web.Response {
	rows, err := model.Query[Credential]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	type row struct {
		ID         int64             `json:"id"`
		Name       string            `json:"name"`
		Provider   string            `json:"provider"`
		Currency   string            `json:"currency"`
		Status     string            `json:"status"`
		Fields     map[string]string `json:"fields"`
		SecretsSet []string          `json:"secrets_set"`
	}
	out := make([]row, 0, len(rows))
	for _, c := range rows {
		cfg, err := OpenConfig(r, c.Config)
		if err != nil {
			return web.Fail(err)
		}
		fields, secrets := publicCredentialFields(c.Provider, cfg)
		out = append(out, row{
			ID: c.ID, Name: c.Name, Provider: c.Provider, Currency: c.Currency, Status: c.Status,
			Fields: fields, SecretsSet: secrets,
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
	Name     string `json:"name"`
	Provider string `json:"provider" transform:"lowercase"`
	Currency string `json:"currency" transform:"uppercase"`
	// Fields left blank arrive as null.
	Fields map[string]*string `json:"fields"`
	Status string             `json:"status" transform:"lowercase"`
}

func (f *credentialForm) fields() map[string]string {
	fields := make(map[string]string, len(f.Fields))
	for key, value := range f.Fields {
		if value != nil {
			fields[key] = *value
		} else {
			fields[key] = ""
		}
	}
	return fields
}

func (f *credentialForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Provider, rule.Required, rule.Func(providerOK)),
		rule.Field(&f.Currency, rule.Func(optionalCurrencyOK)),
		rule.Field(&f.Status, rule.In(CredentialActive, CredentialDisabled, "")),
	)
}

func providerOK(ctx context.Context, field validation.Field) error {
	if knownProvider(field.String()) {
		return nil
	}
	return field.Fail("Unknown payment provider")
}

func optionalProviderOK(ctx context.Context, field validation.Field) error {
	code := strings.TrimSpace(field.String())
	if code == "" || knownProvider(code) {
		return nil
	}
	return field.Fail("Unknown payment provider")
}

func optionalCurrencyOK(ctx context.Context, field validation.Field) error {
	code := strings.TrimSpace(field.String())
	if code == "" || KnownCurrency(code) {
		return nil
	}
	return field.Fail("Unknown currency")
}

func requiredCurrencyOK(ctx context.Context, field validation.Field) error {
	if KnownCurrency(field.String()) {
		return nil
	}
	return field.Fail("Unknown currency")
}

func CredentialStore(r *web.Request) *web.Response {
	form, err := r.Validate[credentialForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Status == "" {
		form.Status = CredentialActive
	}
	if err := validateCredentialFields(form.Provider, form.fields(), nil); err != nil {
		return web.Fail(err)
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
	i18n.Flash(r, "status", "Credential created.")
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
	if err := validateCredentialFields(form.Provider, form.fields(), existing); err != nil {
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
	i18n.Flash(r, "status", "Credential updated.")
	return web.Redirect(tenancyPath(r, "/payments/credentials"))
}

func CredentialDestroy(r *web.Request) *web.Response {
	cred, err := model.FromRoute[Credential](r, "credential")
	if err != nil {
		return web.Fail(err)
	}
	inUse, err := model.Query[Product]().Where("credential_id", "=", cred.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if inUse {
		i18n.Flash(r, "error", "This credential has payment products and can't be deleted.")
		return web.Redirect(tenancyPath(r, "/payments/credentials"))
	}
	if err := model.Delete(r, &cred); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Credential deleted.")
	return web.Redirect(tenancyPath(r, "/payments/credentials"))
}

func publicCredentialFields(provider string, cfg CredentialConfig) (map[string]string, []string) {
	declared := ProviderCredentialFields(provider)
	fields := map[string]string{}
	secrets := make([]string, 0)
	if len(declared) == 0 {
		// Legacy / undeclared: expose non-secret-looking keys only.
		for k, v := range cfg {
			if isSecretKey(k) {
				if strings.TrimSpace(v) != "" {
					secrets = append(secrets, k)
				}
				continue
			}
			fields[k] = v
		}
		return fields, secrets
	}
	for _, f := range declared {
		v := cfg[f.Key]
		if f.Secret {
			if strings.TrimSpace(v) != "" {
				secrets = append(secrets, f.Key)
			}
			continue
		}
		fields[f.Key] = v
	}
	return fields, secrets
}

func isSecretKey(key string) bool {
	k := strings.ToLower(key)
	return k == "api_secret" || strings.Contains(k, "secret") || strings.Contains(k, "private")
}

func validateCredentialFields(provider string, submitted map[string]string, existing CredentialConfig) error {
	declared := ProviderCredentialFields(provider)
	if len(declared) == 0 {
		if len(submitted) > 0 {
			return fmt.Errorf("payments: provider %q does not accept credential fields", provider)
		}
		return nil
	}
	allowed := map[string]module.PaymentCredentialField{}
	for _, f := range declared {
		allowed[f.Key] = f
	}
	for k := range submitted {
		if _, ok := allowed[k]; !ok {
			return fmt.Errorf("payments: unknown credential field %q for %s", k, provider)
		}
	}
	for _, f := range declared {
		if !f.Required {
			continue
		}
		if strings.TrimSpace(submitted[f.Key]) != "" {
			continue
		}
		if f.Secret && existing != nil && strings.TrimSpace(existing[f.Key]) != "" {
			continue
		}
		return inputError("fields."+f.Key, "This field is required.")
	}
	for _, f := range declared {
		if !isOutboundURLField(f.Key) {
			continue
		}
		raw := strings.TrimSpace(submitted[f.Key])
		if raw == "" {
			continue
		}
		if err := safeurl.CheckHTTPHost(raw); err != nil {
			return inputError("fields."+f.Key, err.Error())
		}
	}
	return nil
}

func isOutboundURLField(key string) bool {
	switch strings.ToLower(key) {
	case "gateway", "api_base":
		return true
	}
	return false
}

func sealForm(ctx context.Context, form credentialForm, existing CredentialConfig) (string, error) {
	declared := ProviderCredentialFields(form.Provider)
	cfg := CredentialConfig{}
	if existing != nil {
		maps.Copy(cfg, existing)
	}
	if len(declared) == 0 {
		// Stripe-style: no DB merchant fields.
		return SealConfig(ctx, CredentialConfig{})
	}
	allowed := map[string]module.PaymentCredentialField{}
	for _, f := range declared {
		allowed[f.Key] = f
	}
	// Drop keys not in the new provider's declaration (provider switch).
	for k := range cfg {
		if _, ok := allowed[k]; !ok {
			delete(cfg, k)
		}
	}
	submitted := form.fields()
	for _, f := range declared {
		raw, ok := submitted[f.Key]
		if !ok {
			continue
		}
		val := strings.TrimSpace(raw)
		if f.Secret {
			if val != "" {
				cfg[f.Key] = raw
			}
			continue
		}
		cfg[f.Key] = val
	}
	return SealConfig(ctx, cfg)
}
