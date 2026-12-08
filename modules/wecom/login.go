package wecom

import (
	"context"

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
	wecomplugin "plugins/wecom"
)

const (
	KeyLoginCorpID  = "wecom_login_corp_id"
	KeyLoginAgentID = "wecom_login_agent_id"
	// KeyLoginSecret holds the app secret encrypted with APP_KEY.
	KeyLoginSecret = "wecom_login_secret"
)

// Login is the workspace's own WeCom app for "Continue with WeCom". Its
// corporation is the workspace's, so its members' addresses are trusted.
type Login struct {
	CorpID    string `json:"corp_id"`
	AgentID   string `json:"agent_id"`
	HasSecret bool   `json:"has_secret"`
}

// loadLoginConfig returns the workspace's WeCom app; ok is false until its
// corporation, agent and secret are all saved.
func loadLoginConfig(ctx context.Context) (cfg wecomplugin.Config, ok bool, err error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return wecomplugin.Config{}, false, err
	}
	login := loginFrom(values)
	if login.CorpID == "" || login.AgentID == "" || !login.HasSecret {
		return wecomplugin.Config{}, false, nil
	}
	secret, err := crypt.DecryptString(ctx, values[KeyLoginSecret])
	if err != nil {
		return wecomplugin.Config{}, false, err
	}

	return wecomplugin.Config{CorpID: login.CorpID, AgentID: login.AgentID, Secret: secret, TrustEmail: true}, true, nil
}

func loadLogin(ctx context.Context) (Login, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Login{}, err
	}

	return loginFrom(values), nil
}

func loginFrom(values map[string]string) Login {
	return Login{
		CorpID:    values[KeyLoginCorpID],
		AgentID:   values[KeyLoginAgentID],
		HasSecret: values[KeyLoginSecret] != "",
	}
}

// LoginForm leaves the saved secret alone when Secret is empty, so the page
// never has to send it back. An empty CorpID turns the login off.
type LoginForm struct {
	CorpID  string `json:"corp_id"`
	AgentID string `json:"agent_id"`
	Secret  string `json:"secret"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CorpID, rule.Max(100)),
		rule.Field(&f.AgentID, rule.Max(20), rule.Numeric),
		rule.Field(&f.Secret, rule.Max(200)),
	)
}

func saveLogin(ctx context.Context, form *LoginForm) error {
	if form.CorpID == "" {
		return settings.PutMany(ctx, map[string]string{KeyLoginCorpID: "", KeyLoginAgentID: "", KeyLoginSecret: ""})
	}
	values := map[string]string{KeyLoginCorpID: form.CorpID, KeyLoginAgentID: form.AgentID}
	if form.Secret != "" {
		sealed, err := crypt.EncryptString(ctx, form.Secret)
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
	if form.CorpID != "" {
		missing := validation.Errors{}
		if form.AgentID == "" {
			missing = append(missing, validation.FieldError{Field: "agent_id", Messages: []string{"Enter the agent ID."}})
		}
		if form.Secret == "" && (!before.HasSecret || before.CorpID != form.CorpID) {
			missing = append(missing, validation.FieldError{Field: "secret", Messages: []string{"Enter the app secret."}})
		}
		if len(missing) > 0 {
			return web.Fail(&web.InputError{Fields: missing})
		}
	}
	if err := saveLogin(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := loadLogin(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, loginChanges(before), loginChanges(after))
	inertia.Flash(r, "status", "WeCom login saved.")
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
		KeyLoginCorpID:           login.CorpID,
		KeyLoginAgentID:          login.AgentID,
		"wecom_login_has_secret": login.HasSecret,
	}
}

// appLogin runs the login flow with cfg's app.
func appLogin(cfg wecomplugin.Config) *module.WorkspaceLogin {
	return &module.WorkspaceLogin{
		Redirect: func(r *web.Request) *web.Response { return wecomplugin.Redirect(r, cfg) },
		User:     func(r *web.Request) (*social.Profile, error) { return wecomplugin.User(r, cfg) },
	}
}

// workspaceLogin signs a workspace's people in through its own WeCom app, on
// plans with single sign-on, and the platform console through Settings
// (else WECOM_* env).
var workspaceLogin = module.LoginProvider{
	Providers: []string{string(wecomplugin.Provider)},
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
		envCfg := wecomplugin.ConfigFromEnv(services.From(ctx).Env())
		if !envCfg.Enabled() {
			return nil, nil
		}
		return appLogin(envCfg), nil
	},
}

func loginSectionProps(r *web.Request) (any, error) {
	login, err := loadLogin(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"login": login, "callback": urls.To(r, "/auth/wecom/callback")}, nil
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
