package sms

import (
	"context"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/oplog"
	smsplugin "plugins/sms"
)

const (
	keyDriver           = "sms_driver"
	keySignName         = "sms_sign_name"
	keyTemplateCode     = "sms_template_code"
	keyTemplateAlert    = "sms_template_alert"
	keyDefaultCountry   = "sms_default_country"
	keyLoginEnabled     = "sms_login_enabled"
	keyPasswordReset    = "sms_password_reset_enabled"
	keyAliyunKeyID      = "sms_aliyun_access_key_id"
	keyAliyunKeySecret  = "sms_aliyun_access_key_secret"
	keyAliyunEndpoint   = "sms_aliyun_endpoint"
	keyTencentSecretID  = "sms_tencent_secret_id"
	keyTencentSecretKey = "sms_tencent_secret_key"
	keyTencentAppID     = "sms_tencent_sdk_app_id"
	keyTencentRegion    = "sms_tencent_region"
	keyTencentEndpoint  = "sms_tencent_endpoint"
	keyTwilioAccountSID = "sms_twilio_account_sid"
	keyTwilioAuthToken  = "sms_twilio_auth_token"
	keyTwilioFrom       = "sms_twilio_from"
	keyTwilioEndpoint   = "sms_twilio_endpoint"
)

// gatewayCtx reads and writes the install-wide gateway on the platform DB
// when tenancy is on; otherwise the single settings table.
func gatewayCtx(ctx context.Context) context.Context {
	if tenancy.Enabled(ctx) {
		return tenancy.Platform(ctx)
	}
	return ctx
}

func resolveGateway(ctx context.Context) (smsplugin.Config, error) {
	return loadGatewayConfig(gatewayCtx(ctx))
}

func loadGatewayConfig(ctx context.Context) (smsplugin.Config, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return smsplugin.Config{}, err
	}
	if strings.TrimSpace(values[keyDriver]) == "" {
		return smsplugin.Config{}, nil
	}
	cfg := smsplugin.Config{
		Driver:         strings.ToLower(strings.TrimSpace(values[keyDriver])),
		SignName:       values[keySignName],
		CodeTemplate:   values[keyTemplateCode],
		AlertTemplate:  values[keyTemplateAlert],
		DefaultCountry: values[keyDefaultCountry],
		Login:          values[keyLoginEnabled] == "true",
		PasswordReset:  values[keyPasswordReset] != "false",

		AliyunAccessKeyID: values[keyAliyunKeyID],
		AliyunEndpoint:    values[keyAliyunEndpoint],
		TencentSecretID:   values[keyTencentSecretID],
		TencentAppID:      values[keyTencentAppID],
		TencentRegion:     values[keyTencentRegion],
		TencentEndpoint:   values[keyTencentEndpoint],
		TwilioAccountSID:  values[keyTwilioAccountSID],
		TwilioFrom:        values[keyTwilioFrom],
		TwilioEndpoint:    values[keyTwilioEndpoint],
	}
	if cfg.AliyunAccessKeySecret, err = decryptSetting(ctx, values[keyAliyunKeySecret]); err != nil {
		return smsplugin.Config{}, err
	}
	if cfg.TencentSecretKey, err = decryptSetting(ctx, values[keyTencentSecretKey]); err != nil {
		return smsplugin.Config{}, err
	}
	if cfg.TwilioAuthToken, err = decryptSetting(ctx, values[keyTwilioAuthToken]); err != nil {
		return smsplugin.Config{}, err
	}
	return cfg, nil
}

func decryptSetting(ctx context.Context, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	return crypt.DecryptString(ctx, sealed)
}

// Gateway is the form shown on Settings: secrets never leave the server.
type Gateway struct {
	Driver         string `json:"driver"`
	SignName       string `json:"sign_name"`
	CodeTemplate   string `json:"code_template"`
	AlertTemplate  string `json:"alert_template"`
	DefaultCountry string `json:"default_country"`
	Login          bool   `json:"login"`
	PasswordReset  bool   `json:"password_reset"`

	AliyunAccessKeyID   string `json:"aliyun_access_key_id"`
	HasAliyunSecret     bool   `json:"has_aliyun_secret"`
	AliyunEndpoint      string `json:"aliyun_endpoint"`
	TencentSecretID     string `json:"tencent_secret_id"`
	HasTencentSecretKey bool   `json:"has_tencent_secret_key"`
	TencentAppID        string `json:"tencent_sdk_app_id"`
	TencentRegion       string `json:"tencent_region"`
	TencentEndpoint     string `json:"tencent_endpoint"`
	TwilioAccountSID    string `json:"twilio_account_sid"`
	HasTwilioAuthToken  bool   `json:"has_twilio_auth_token"`
	TwilioFrom          string `json:"twilio_from"`
	TwilioEndpoint      string `json:"twilio_endpoint"`

	// FromEnv is true when Settings has no driver and the env snapshot is on.
	FromEnv bool `json:"from_env"`
}

func loadGateway(ctx context.Context) (Gateway, error) {
	values, err := settings.Map(gatewayCtx(ctx))
	if err != nil {
		return Gateway{}, err
	}
	g := Gateway{
		Driver:         values[keyDriver],
		SignName:       values[keySignName],
		CodeTemplate:   values[keyTemplateCode],
		AlertTemplate:  values[keyTemplateAlert],
		DefaultCountry: values[keyDefaultCountry],
		Login:          values[keyLoginEnabled] == "true",
		PasswordReset:  values[keyPasswordReset] != "false",

		AliyunAccessKeyID:   values[keyAliyunKeyID],
		HasAliyunSecret:     values[keyAliyunKeySecret] != "",
		AliyunEndpoint:      values[keyAliyunEndpoint],
		TencentSecretID:     values[keyTencentSecretID],
		HasTencentSecretKey: values[keyTencentSecretKey] != "",
		TencentAppID:        values[keyTencentAppID],
		TencentRegion:       values[keyTencentRegion],
		TencentEndpoint:     values[keyTencentEndpoint],
		TwilioAccountSID:    values[keyTwilioAccountSID],
		HasTwilioAuthToken:  values[keyTwilioAuthToken] != "",
		TwilioFrom:          values[keyTwilioFrom],
		TwilioEndpoint:      values[keyTwilioEndpoint],
	}
	if g.Driver == "" {
		env := smsplugin.From(ctx).Config()
		g.FromEnv = env.Driver != ""
		if g.FromEnv {
			g.Login = env.Login
			g.PasswordReset = env.PasswordReset
		}
	}
	return g, nil
}

type GatewayForm struct {
	Driver         string `json:"driver"`
	SignName       string `json:"sign_name"`
	CodeTemplate   string `json:"code_template"`
	AlertTemplate  string `json:"alert_template"`
	DefaultCountry string `json:"default_country"`
	Login          bool   `json:"login"`
	PasswordReset  bool   `json:"password_reset"`

	AliyunAccessKeyID     string `json:"aliyun_access_key_id"`
	AliyunAccessKeySecret string `json:"aliyun_access_key_secret"`
	AliyunEndpoint        string `json:"aliyun_endpoint"`
	TencentSecretID       string `json:"tencent_secret_id"`
	TencentSecretKey      string `json:"tencent_secret_key"`
	TencentAppID          string `json:"tencent_sdk_app_id"`
	TencentRegion         string `json:"tencent_region"`
	TencentEndpoint       string `json:"tencent_endpoint"`
	TwilioAccountSID      string `json:"twilio_account_sid"`
	TwilioAuthToken       string `json:"twilio_auth_token"`
	TwilioFrom            string `json:"twilio_from"`
	TwilioEndpoint        string `json:"twilio_endpoint"`
}

func (f *GatewayForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Driver, rule.Max(20), rule.In("", smsplugin.Aliyun, smsplugin.Tencent, smsplugin.Twilio)),
		rule.Field(&f.SignName, rule.Max(100)),
		rule.Field(&f.CodeTemplate, rule.Max(500)),
		rule.Field(&f.AlertTemplate, rule.Max(500)),
		rule.Field(&f.DefaultCountry, rule.Max(10)),
		rule.Field(&f.AliyunAccessKeyID, rule.Max(200)),
		rule.Field(&f.AliyunAccessKeySecret, rule.Max(200)),
		rule.Field(&f.AliyunEndpoint, rule.Max(200)),
		rule.Field(&f.TencentSecretID, rule.Max(200)),
		rule.Field(&f.TencentSecretKey, rule.Max(200)),
		rule.Field(&f.TencentAppID, rule.Max(100)),
		rule.Field(&f.TencentRegion, rule.Max(50)),
		rule.Field(&f.TencentEndpoint, rule.Max(200)),
		rule.Field(&f.TwilioAccountSID, rule.Max(200)),
		rule.Field(&f.TwilioAuthToken, rule.Max(200)),
		rule.Field(&f.TwilioFrom, rule.Max(40)),
		rule.Field(&f.TwilioEndpoint, rule.Max(200)),
	)
}

func saveGateway(ctx context.Context, form *GatewayForm) error {
	ctx = gatewayCtx(ctx)
	existing, err := settings.Map(ctx)
	if err != nil {
		return err
	}
	values := map[string]string{
		keyDriver:           strings.ToLower(strings.TrimSpace(form.Driver)),
		keySignName:         form.SignName,
		keyTemplateCode:     form.CodeTemplate,
		keyTemplateAlert:    form.AlertTemplate,
		keyDefaultCountry:   form.DefaultCountry,
		keyLoginEnabled:     boolSetting(form.Login),
		keyPasswordReset:    boolSetting(form.PasswordReset),
		keyAliyunKeyID:      form.AliyunAccessKeyID,
		keyAliyunEndpoint:   form.AliyunEndpoint,
		keyTencentSecretID:  form.TencentSecretID,
		keyTencentAppID:     form.TencentAppID,
		keyTencentRegion:    form.TencentRegion,
		keyTencentEndpoint:  form.TencentEndpoint,
		keyTwilioAccountSID: form.TwilioAccountSID,
		keyTwilioFrom:       form.TwilioFrom,
		keyTwilioEndpoint:   form.TwilioEndpoint,
	}
	if form.Driver == "" {
		values[keyAliyunKeySecret] = ""
		values[keyTencentSecretKey] = ""
		values[keyTwilioAuthToken] = ""
		return settings.PutMany(ctx, values)
	}
	if values[keyAliyunKeySecret], err = sealOrKeep(ctx, form.AliyunAccessKeySecret, existing[keyAliyunKeySecret]); err != nil {
		return err
	}
	if values[keyTencentSecretKey], err = sealOrKeep(ctx, form.TencentSecretKey, existing[keyTencentSecretKey]); err != nil {
		return err
	}
	if values[keyTwilioAuthToken], err = sealOrKeep(ctx, form.TwilioAuthToken, existing[keyTwilioAuthToken]); err != nil {
		return err
	}
	if _, err := (smsplugin.Config{
		Driver: values[keyDriver], SignName: values[keySignName],
		CodeTemplate: values[keyTemplateCode], AlertTemplate: values[keyTemplateAlert],
		DefaultCountry: values[keyDefaultCountry],
		AliyunEndpoint: values[keyAliyunEndpoint], TencentEndpoint: values[keyTencentEndpoint],
		TencentRegion: values[keyTencentRegion], TwilioEndpoint: values[keyTwilioEndpoint],
		TwilioFrom: values[keyTwilioFrom],
	}).Complete(); err != nil {
		return &web.InputError{Fields: validation.Errors{{Field: "driver", Messages: []string{err.Error()}}}}
	}
	return settings.PutMany(ctx, values)
}

func boolSetting(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func sealOrKeep(ctx context.Context, next, sealed string) (string, error) {
	if next != "" {
		return crypt.EncryptString(ctx, next)
	}
	return sealed, nil
}

func UpdateGateway(r *web.Request) *web.Response {
	form, err := r.Validate[GatewayForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadGateway(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := saveGateway(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := loadGateway(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, gatewayChanges(before), gatewayChanges(after))
	inertia.Flash(r, "status", "SMS gateway saved.")
	return redirectSettings(r)
}

func gatewayChanges(g Gateway) map[string]any {
	return map[string]any{
		keyDriver: g.Driver, keySignName: g.SignName,
		keyTemplateCode: g.CodeTemplate, keyTemplateAlert: g.AlertTemplate,
		keyLoginEnabled: g.Login, keyPasswordReset: g.PasswordReset,
		"sms_aliyun_secret_set":  g.HasAliyunSecret,
		"sms_tencent_secret_set": g.HasTencentSecretKey,
		"sms_twilio_token_set":   g.HasTwilioAuthToken,
	}
}

func gatewayProps(r *web.Request) (any, error) {
	gateway, err := loadGateway(r)
	if err != nil {
		return nil, err
	}
	if !authz.Can(r, "settings.manage") {
		gateway.AliyunAccessKeyID = masked(gateway.AliyunAccessKeyID)
		gateway.TencentSecretID = masked(gateway.TencentSecretID)
		gateway.TwilioAccountSID = masked(gateway.TwilioAccountSID)
	}
	return map[string]any{"gateway": gateway}, nil
}

func masked(value string) string {
	if value == "" {
		return ""
	}
	return "********"
}
