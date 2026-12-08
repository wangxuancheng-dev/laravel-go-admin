package dingtalk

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
	"app/services"
	dingtalkplugin "plugins/dingtalk"
)

const (
	KeyLoginClientID = "dingtalk_login_client_id"
	// KeyLoginSecret holds the app secret encrypted with APP_KEY.
	KeyLoginSecret = "dingtalk_login_secret"
	// KeyLoginCorpIDs lists the trusted organizations, comma-separated.
	KeyLoginCorpIDs = "dingtalk_login_corp_ids"
)

// Login is the workspace's own DingTalk app for "Continue with DingTalk".
// Its people sign in through it, and only its organizations' email addresses
// are trusted, so one workspace can't vouch for another's users.
type Login struct {
	ClientID  string   `json:"client_id"`
	HasSecret bool     `json:"has_secret"`
	CorpIDs   []string `json:"corp_ids"`
}

// loadLoginConfig returns the workspace's DingTalk app; ok is false until
// both its client ID and secret are saved.
func loadLoginConfig(ctx context.Context) (cfg dingtalkplugin.Config, ok bool, err error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return dingtalkplugin.Config{}, false, err
	}
	login := loginFrom(values)
	if login.ClientID == "" || !login.HasSecret {
		return dingtalkplugin.Config{}, false, nil
	}
	secret, err := crypt.DecryptString(ctx, values[KeyLoginSecret])
	if err != nil {
		return dingtalkplugin.Config{}, false, err
	}
	return dingtalkplugin.Config{
		ClientID:     login.ClientID,
		ClientSecret: secret,
		CorpIDs:      login.CorpIDs,
	}, true, nil
}

// loadLogin returns the workspace's DingTalk app as its form shows it.
func loadLogin(ctx context.Context) (Login, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Login{}, err
	}
	return loginFrom(values), nil
}

func loginFrom(values map[string]string) Login {
	return Login{
		ClientID:  values[KeyLoginClientID],
		HasSecret: values[KeyLoginSecret] != "",
		CorpIDs:   corpIDs(values[KeyLoginCorpIDs]),
	}
}

func corpIDs(value string) []string {
	ids := []string{}
	for id := range strings.FieldsFuncSeq(value, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' }) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// LoginForm leaves the saved secret alone when ClientSecret is empty, so
// the page never has to send it back. An empty ClientID turns the login off.
type LoginForm struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	CorpIDs      string `json:"corp_ids"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Max(100)),
		rule.Field(&f.ClientSecret, rule.Max(200)),
		rule.Field(&f.CorpIDs, rule.Max(1000)),
	)
}

func saveLogin(ctx context.Context, form *LoginForm) error {
	values := map[string]string{
		KeyLoginClientID: form.ClientID,
		KeyLoginCorpIDs:  strings.Join(corpIDs(form.CorpIDs), ","),
	}
	switch {
	case form.ClientID == "":
		values[KeyLoginSecret] = ""
	case form.ClientSecret != "":
		sealed, err := crypt.EncryptString(ctx, form.ClientSecret)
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
	if form.ClientID != "" && form.ClientSecret == "" && (!before.HasSecret || before.ClientID != form.ClientID) {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "client_secret", Messages: []string{"Enter the app secret."}}}})
	}
	if err := saveLogin(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := loadLogin(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, loginChanges(before), loginChanges(after))
	inertia.Flash(r, "status", "DingTalk login saved.")
	return redirectLoginSecurity(r)
}

func redirectLoginSecurity(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Platform {
		return web.RedirectRoute("platform.login-security.edit")
	}
	return web.RedirectRoute("login-security.edit")
}

func loginChanges(login Login) map[string]any {
	return map[string]any{
		KeyLoginClientID:            login.ClientID,
		KeyLoginCorpIDs:             strings.Join(login.CorpIDs, ","),
		"dingtalk_login_has_secret": login.HasSecret,
	}
}

// appLogin runs the OAuth flow with cfg's app.
func appLogin(cfg dingtalkplugin.Config) *module.WorkspaceLogin {
	return &module.WorkspaceLogin{
		Redirect: func(r *web.Request) *web.Response { return dingtalkplugin.Redirect(r, cfg) },
		User:     func(r *web.Request) (*social.Profile, error) { return dingtalkplugin.User(r, cfg) },
	}
}

// workspaceLogin signs a workspace's people in through its own DingTalk app,
// on plans with single sign-on, and the platform console through Settings
// (else DINGTALK_* env).
var workspaceLogin = module.LoginProvider{
	Providers: []string{string(dingtalkplugin.Provider)},
	Workspace: func(ctx context.Context, _ string) (*module.WorkspaceLogin, error) {
		cfg, ok, err := loadLoginConfig(ctx)
		if err != nil || !ok {
			return nil, err
		}
		return appLogin(cfg), nil
	},
	Platform: func(ctx context.Context, _ string) (*module.WorkspaceLogin, error) {
		cfg, ok, err := loadLoginConfig(ctx)
		if err != nil {
			return nil, err
		}
		if ok {
			return appLogin(cfg), nil
		}
		envCfg := dingtalkplugin.ConfigFromEnv(services.From(ctx).Env())
		if envCfg.ClientID == "" || envCfg.ClientSecret == "" {
			return nil, nil
		}
		return appLogin(envCfg), nil
	},
	// A DingTalk user outside the trusted organizations learns its corp ID,
	// for an administrator to add.
	Refused: func(profile *social.Profile) string {
		corpID, _ := profile.Raw["corp_id"].(string)
		if profile.Email == "" || corpID == "" {
			return ""
		}
		return "Your DingTalk organization (" + corpID + ") isn't trusted here. Ask an administrator to add it."
	},
}

func loginSectionProps(r *web.Request) (any, error) {
	login, err := loadLogin(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"login": login, "callback": urls.To(r, "/auth/dingtalk/callback")}, nil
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
