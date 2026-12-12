package oidc

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/safeurl"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/oplog"
)

const (
	ProviderName = "oidc"

	KeyDisplayName  = "oidc_login_display_name"
	KeyIssuer       = "oidc_login_issuer"
	KeyAuthorizeURL = "oidc_login_authorize_url"
	KeyTokenURL     = "oidc_login_token_url"
	KeyUserInfoURL  = "oidc_login_userinfo_url"
	KeyClientID     = "oidc_login_client_id"
	// KeyClientSecret holds the client secret encrypted with APP_KEY.
	KeyClientSecret = "oidc_login_client_secret"
	KeyScopes       = "oidc_login_scopes"

	defaultScopes = "openid profile email"
)

// Login is the workspace's OIDC configuration as the Login security page displays it.
type Login struct {
	DisplayName  string `json:"display_name"`
	Issuer       string `json:"issuer"`
	AuthorizeURL string `json:"authorize_url"`
	TokenURL     string `json:"token_url"`
	UserInfoURL  string `json:"userinfo_url"`
	ClientID     string `json:"client_id"`
	HasSecret    bool   `json:"has_secret"`
	Scopes       string `json:"scopes"`
}

// Config is the decrypted runtime OIDC configuration for a workspace or platform.
type Config struct {
	DisplayName  string
	Issuer       string
	AuthorizeURL string
	TokenURL     string
	UserInfoURL  string
	ClientID     string
	ClientSecret string
	Scopes       []string
}

// LoadLoginConfig returns the workspace's OIDC config; ok is false until
// client ID, secret, and all three endpoints are saved.
func LoadLoginConfig(ctx context.Context) (cfg Config, ok bool, err error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Config{}, false, err
	}
	login := loginFrom(values)
	if login.ClientID == "" || !login.HasSecret || login.AuthorizeURL == "" || login.TokenURL == "" || login.UserInfoURL == "" {
		return Config{}, false, nil
	}
	secret, err := crypt.DecryptString(ctx, values[KeyClientSecret])
	if err != nil {
		return Config{}, false, err
	}
	scopes := strings.Fields(login.Scopes)
	if len(scopes) == 0 {
		scopes = strings.Fields(defaultScopes)
	}
	return Config{
		DisplayName:  login.DisplayName,
		Issuer:       login.Issuer,
		AuthorizeURL: login.AuthorizeURL,
		TokenURL:     login.TokenURL,
		UserInfoURL:  login.UserInfoURL,
		ClientID:     login.ClientID,
		ClientSecret: secret,
		Scopes:       scopes,
	}, true, nil
}

func loadLogin(ctx context.Context) (Login, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Login{}, err
	}
	return loginFrom(values), nil
}

func loginFrom(values map[string]string) Login {
	scopes := strings.TrimSpace(values[KeyScopes])
	if scopes == "" {
		scopes = defaultScopes
	}
	return Login{
		DisplayName:  values[KeyDisplayName],
		Issuer:       values[KeyIssuer],
		AuthorizeURL: values[KeyAuthorizeURL],
		TokenURL:     values[KeyTokenURL],
		UserInfoURL:  values[KeyUserInfoURL],
		ClientID:     values[KeyClientID],
		HasSecret:    values[KeyClientSecret] != "",
		Scopes:       scopes,
	}
}

// LoginForm leaves the saved secret alone when ClientSecret is empty.
// An empty ClientID turns OIDC login off.
type LoginForm struct {
	DisplayName  string `json:"display_name"`
	Issuer       string `json:"issuer"`
	AuthorizeURL string `json:"authorize_url"`
	TokenURL     string `json:"token_url"`
	UserInfoURL  string `json:"userinfo_url"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Scopes       string `json:"scopes"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DisplayName, rule.Max(60)),
		rule.Field(&f.Issuer, rule.Max(500)),
		rule.Field(&f.AuthorizeURL, rule.Max(500)),
		rule.Field(&f.TokenURL, rule.Max(500)),
		rule.Field(&f.UserInfoURL, rule.Max(500)),
		rule.Field(&f.ClientID, rule.Max(200)),
		rule.Field(&f.ClientSecret, rule.Max(500)),
		rule.Field(&f.Scopes, rule.Max(300)),
	)
}

func saveLogin(ctx context.Context, form *LoginForm) error {
	scopes := strings.Join(strings.Fields(form.Scopes), " ")
	if scopes == "" {
		scopes = defaultScopes
	}
	values := map[string]string{
		KeyDisplayName:  strings.TrimSpace(form.DisplayName),
		KeyIssuer:       strings.TrimSpace(form.Issuer),
		KeyAuthorizeURL: strings.TrimSpace(form.AuthorizeURL),
		KeyTokenURL:     strings.TrimSpace(form.TokenURL),
		KeyUserInfoURL:  strings.TrimSpace(form.UserInfoURL),
		KeyClientID:     strings.TrimSpace(form.ClientID),
		KeyScopes:       scopes,
	}
	switch {
	case values[KeyClientID] == "":
		values[KeyClientSecret] = ""
	case form.ClientSecret != "":
		sealed, err := crypt.EncryptString(ctx, form.ClientSecret)
		if err != nil {
			return err
		}
		values[KeyClientSecret] = sealed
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

	form.DisplayName = strings.TrimSpace(form.DisplayName)
	form.Issuer = strings.TrimSpace(form.Issuer)
	form.AuthorizeURL = strings.TrimSpace(form.AuthorizeURL)
	form.TokenURL = strings.TrimSpace(form.TokenURL)
	form.UserInfoURL = strings.TrimSpace(form.UserInfoURL)
	form.ClientID = strings.TrimSpace(form.ClientID)

	if form.ClientID != "" {
		var errs validation.Errors
		if form.ClientSecret == "" && (!before.HasSecret || before.ClientID != form.ClientID) {
			errs = append(errs, validation.FieldError{Field: "client_secret", Messages: []string{i18n.Msg("integrations.client_secret_required")}})
		}
		// Fill missing endpoints from discovery when an issuer URL is provided.
		if form.Issuer != "" && (form.AuthorizeURL == "" || form.TokenURL == "" || form.UserInfoURL == "") {
			if err := checkEndpointURL(form.Issuer); err != nil {
				errs = append(errs, validation.FieldError{Field: "issuer", Messages: []string{err.Error()}})
			} else if doc, err := fetchDiscovery(r, form.Issuer); err != nil {
				errs = append(errs, validation.FieldError{Field: "issuer", Messages: []string{err.Error()}})
			} else {
				if form.AuthorizeURL == "" {
					form.AuthorizeURL = doc.AuthorizationEndpoint
				}
				if form.TokenURL == "" {
					form.TokenURL = doc.TokenEndpoint
				}
				if form.UserInfoURL == "" {
					form.UserInfoURL = doc.UserInfoEndpoint
				}
			}
		}
		for _, field := range []struct {
			name string
			val  string
		}{
			{"authorize_url", form.AuthorizeURL},
			{"token_url", form.TokenURL},
			{"userinfo_url", form.UserInfoURL},
		} {
			if field.val == "" {
				errs = append(errs, validation.FieldError{Field: field.name, Messages: []string{i18n.Msg("integrations.field_required")}})
			} else if err := checkEndpointURL(field.val); err != nil {
				errs = append(errs, validation.FieldError{Field: field.name, Messages: []string{err.Error()}})
			}
		}
		if len(errs) > 0 {
			return i18n.Fail(r, &web.InputError{Fields: errs})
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
	i18n.Flash(r, "status", "oidc.login_saved")
	return redirectLoginSecurity(r)
}

type discoverForm struct {
	Issuer string `json:"issuer"`
}

func (f *discoverForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Issuer, rule.Required, rule.Max(500)),
	)
}

// Discover fetches the IdP's .well-known/openid-configuration document so the
// admin form can prefill the authorization, token, and userinfo endpoints.
func Discover(r *web.Request) *web.Response {
	form, err := r.Validate[discoverForm]()
	if err != nil {
		return web.Fail(err)
	}
	issuer := strings.TrimSpace(form.Issuer)
	if err := checkEndpointURL(issuer); err != nil {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "issuer", Messages: []string{err.Error()}}}})
	}
	doc, err := fetchDiscovery(r, issuer)
	if err != nil {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "issuer", Messages: []string{err.Error()}}}})
	}
	return web.JSON(doc)
}

func checkEndpointURL(raw string) error {
	if safeurl.TestingAllow != nil && safeurl.TestingAllow(raw) {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || strings.ToLower(u.Scheme) != "https" {
		return &urlError{"URL must use https."}
	}
	return safeurl.CheckHTTP(raw)
}

type urlError struct{ msg string }

func (e *urlError) Error() string { return e.msg }

func redirectLoginSecurity(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Platform {
		return web.RedirectRoute("platform.login-security.edit")
	}
	return web.RedirectRoute("login-security.edit")
}

func loginChanges(login Login) map[string]any {
	return map[string]any{
		KeyDisplayName:          login.DisplayName,
		KeyIssuer:               login.Issuer,
		KeyAuthorizeURL:         login.AuthorizeURL,
		KeyTokenURL:             login.TokenURL,
		KeyUserInfoURL:          login.UserInfoURL,
		KeyClientID:             login.ClientID,
		KeyScopes:               login.Scopes,
		"oidc_login_has_secret": login.HasSecret,
	}
}

func appLogin(cfg Config) *module.WorkspaceLogin {
	return &module.WorkspaceLogin{
		Label:    cfg.DisplayName,
		Redirect: func(r *web.Request) *web.Response { return redirect(r, cfg) },
		User:     func(r *web.Request) (*social.Profile, error) { return userProfile(r, cfg) },
	}
}

var workspaceLogin = module.LoginProvider{
	Providers: []string{ProviderName},
	Workspace: func(ctx context.Context, provider string) (*module.WorkspaceLogin, error) {
		cfg, ok, err := LoadLoginConfig(ctx)
		if err != nil || !ok {
			return nil, err
		}
		return appLogin(cfg), nil
	},
	Platform: func(ctx context.Context, provider string) (*module.WorkspaceLogin, error) {
		cfg, ok, err := LoadLoginConfig(ctx)
		if err != nil || !ok {
			return nil, err
		}
		return appLogin(cfg), nil
	},
}

func loginSectionProps(r *web.Request) (any, error) {
	login, err := loadLogin(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"login":    login,
		"callback": urls.To(r, "/auth/"+ProviderName+"/callback"),
	}, nil
}

var loginSection = module.Section{
	Page: "login-security",
	Props: func(r *web.Request) (any, error) {
		if !tenancy.OnTenantDatabase(r) || !features.Enabled(r, features.SSO) {
			return nil, nil
		}
		return loginSectionProps(r)
	},
}

var platformLoginSection = module.Section{
	Page:  "login-security",
	Props: loginSectionProps,
}
