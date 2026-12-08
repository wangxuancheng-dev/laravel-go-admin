package feishu

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/oplog"
	feishuplugin "plugins/feishu"
)

const (
	KeyLoginRegion = "feishu_login_region"
	KeyLoginAppID  = "feishu_login_app_id"
	// KeyLoginSecret holds the app secret encrypted with APP_KEY.
	KeyLoginSecret = "feishu_login_secret"
	// KeyLoginTenantKeys lists the trusted organizations, comma-separated.
	KeyLoginTenantKeys = "feishu_login_tenant_keys"
)

// Login is the workspace's own Feishu app for "Continue with Feishu".
// Its people sign in through it, and only its organizations' email addresses
// are trusted, so one workspace can't vouch for another's users.
type Login struct {
	Region     string   `json:"region"`
	AppID      string   `json:"app_id"`
	HasSecret  bool     `json:"has_secret"`
	TenantKeys []string `json:"tenant_keys"`
}

// loadLoginConfig returns the workspace's Feishu app; ok is false until
// both its ID and secret are saved.
func loadLoginConfig(ctx context.Context) (cfg feishuplugin.Config, ok bool, err error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return feishuplugin.Config{}, false, err
	}
	login := loginFrom(values)
	if login.AppID == "" || !login.HasSecret {
		return feishuplugin.Config{}, false, nil
	}
	secret, err := crypt.DecryptString(ctx, values[KeyLoginSecret])
	if err != nil {
		return feishuplugin.Config{}, false, err
	}
	return feishuplugin.Config{
		Region:       login.Region,
		ClientID:     login.AppID,
		ClientSecret: secret,
		TenantKeys:   login.TenantKeys,
	}, true, nil
}

// loadLogin returns the workspace's Feishu app as its form shows it.
func loadLogin(ctx context.Context) (Login, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Login{}, err
	}
	return loginFrom(values), nil
}

func loginFrom(values map[string]string) Login {
	region := values[KeyLoginRegion]
	if region == "" {
		region = feishuplugin.Regions[0]
	}
	return Login{
		Region:     region,
		AppID:      values[KeyLoginAppID],
		HasSecret:  values[KeyLoginSecret] != "",
		TenantKeys: tenantKeys(values[KeyLoginTenantKeys]),
	}
}

func tenantKeys(value string) []string {
	keys := []string{}
	for key := range strings.FieldsFuncSeq(value, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' }) {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// LoginForm leaves the saved secret alone when AppSecret is empty, so
// the page never has to send it back. An empty AppID turns the login off.
type LoginForm struct {
	Region     string `json:"region"`
	AppID      string `json:"app_id"`
	AppSecret  string `json:"app_secret"`
	TenantKeys string `json:"tenant_keys"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Region, rule.Required, rule.In(feishuplugin.Regions...)),
		rule.Field(&f.AppID, rule.Max(100)),
		rule.Field(&f.AppSecret, rule.Max(200)),
		rule.Field(&f.TenantKeys, rule.Max(1000)),
	)
}

func saveLogin(ctx context.Context, form *LoginForm) error {
	values := map[string]string{
		KeyLoginRegion:     form.Region,
		KeyLoginAppID:      form.AppID,
		KeyLoginTenantKeys: strings.Join(tenantKeys(form.TenantKeys), ","),
	}
	switch {
	case form.AppID == "":
		values[KeyLoginSecret] = ""
	case form.AppSecret != "":
		sealed, err := crypt.EncryptString(ctx, form.AppSecret)
		if err != nil {
			return err
		}
		values[KeyLoginSecret] = sealed
	}
	return settings.PutMany(ctx, values)
}

func UpdateLogin(r *web.Request) *web.Response {
	form, err := r.Validate[LoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadLogin(r)
	if err != nil {
		return web.Fail(err)
	}
	if form.AppID != "" && form.AppSecret == "" && (!before.HasSecret || before.AppID != form.AppID) {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "app_secret", Messages: []string{"Enter the app secret."}}}})
	}
	if err := saveLogin(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := loadLogin(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, loginChanges(before), loginChanges(after))
	inertia.Flash(r, "status", "Feishu login saved.")
	return redirectLoginSecurity(r)
}

func redirectLoginSecurity(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Platform {
		return web.RedirectRoute("platform.login-security.edit")
	}
	return web.RedirectRoute("login-security.edit")
}

// callbacks are the redirect URLs to enter in the Feishu app, by region.
func callbacks(ctx context.Context) map[string]string {
	out := make(map[string]string, len(feishuplugin.Regions))
	for _, region := range feishuplugin.Regions {
		out[region] = urls.To(ctx, "/auth/"+region+"/callback")
	}
	return out
}

func loginChanges(login Login) map[string]any {
	return map[string]any{
		KeyLoginRegion:            login.Region,
		KeyLoginAppID:             login.AppID,
		KeyLoginTenantKeys:        strings.Join(login.TenantKeys, ","),
		"feishu_login_has_secret": login.HasSecret,
	}
}

func appLogin(cfg feishuplugin.Config) *module.WorkspaceLogin {
	return &module.WorkspaceLogin{
		Redirect: func(r *web.Request) *web.Response { return feishuplugin.Redirect(r, cfg) },
		User:     func(r *web.Request) (*social.Profile, error) { return feishuplugin.User(r, cfg) },
	}
}

// workspaceLogin signs a workspace's people in through its own Feishu app,
// on plans with single sign-on, and the platform console through Settings
// (else the package's FEISHU_* SocialProvider).
var workspaceLogin = module.LoginProvider{
	Providers: feishuplugin.Regions,
	Workspace: func(ctx context.Context, provider string) (*module.WorkspaceLogin, error) {
		cfg, ok, err := loadLoginConfig(ctx)
		if err != nil || !ok || cfg.Region != provider {
			return nil, err
		}
		return appLogin(cfg), nil
	},
	Platform: func(ctx context.Context, provider string) (*module.WorkspaceLogin, error) {
		cfg, ok, err := loadLoginConfig(ctx)
		if err != nil {
			return nil, err
		}
		if ok && cfg.Region == provider {
			return appLogin(cfg), nil
		}
		return nil, nil
	},
	// A Feishu user outside the trusted organizations learns its key, for an
	// administrator to add.
	Refused: func(profile *social.Profile) string {
		tenantKey, _ := profile.Raw["tenant_key"].(string)
		if profile.Email == "" || tenantKey == "" {
			return ""
		}
		return "Your Feishu organization (" + tenantKey + ") isn't trusted here. Ask an administrator to add it."
	},
}

func loginSectionProps(r *web.Request) (any, error) {
	login, err := loadLogin(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"login": login, "callbacks": callbacks(r)}, nil
}

// loginSection is the app's form on Login security, in a workspace whose
// plan includes single sign-on.
var loginSection = module.Section{
	Page: "login-security",
	Props: func(r *web.Request) (any, error) {
		if !tenancy.OnTenantDatabase(r) || !features.Enabled(r, features.SSO) {
			return nil, nil
		}
		return loginSectionProps(r)
	},
}

// platformLoginSection is the same form on the platform Login security page.
var platformLoginSection = module.Section{
	Page:  "login-security",
	Props: loginSectionProps,
}
