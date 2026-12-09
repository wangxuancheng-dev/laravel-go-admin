// Package feishu connects a Laravel for Go application to Feishu (or Lark):
// "Continue with Feishu" social login, and a notification channel that posts
// to group bots (see BotChannel). Install it by listing it in the
// application's options:
//
//	laravel.Options{
//		Packages: []laravel.Package{feishu.New()},
//	}
//
// Day-to-day login apps are configured in Login security (Settings). Its
// callback URL is /auth/feishu/callback (/auth/lark/callback for Lark).
// Package tests (and rare boot-time stubs) may pass credentials through
// [New]'s configure hooks; FEISHU_* env is not an install fallback.
//
// Feishu email addresses are typed in by each organization's administrators,
// not verified by Feishu, so the package reports an address as verified only
// for the organizations (tenant keys) listed on the saved app.
//
// An application with a Feishu app per customer logs in with [Redirect] and
// [User], passing each request's app and trusted organizations.
package feishu

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
)

// Config holds the package's settings, read from the environment by [New]'s
// package and then changed by its configure functions.
type Config struct {
	// Region is "feishu" (open.feishu.cn) or "lark" (open.larksuite.com). It
	// also names the social provider, and so the callback path.
	Region       string
	ClientID     string
	ClientSecret string
	// RedirectURI overrides the default /auth/{region}/callback.
	RedirectURI string
	// Scopes asks for permissions beyond the basic profile. The default,
	// contact:user.email:readonly, returns the user's email address; enable it
	// for the app in the Feishu developer console too.
	Scopes []string
	// TenantKeys lists the organizations whose email addresses are trusted.
	TenantKeys []string
	// AccountsURL and OpenURL override the region's hosts, such as for tests.
	AccountsURL string
	OpenURL     string
}

// Package is the installable package.
type Package struct {
	configure []func(cfg *Config)
}

// New returns the package. Each configure function runs after the
// environment is read, so code can override any setting.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// Register registers the group bot channel. A social provider is registered
// only when New(configure...) supplies credentials (tests); day-to-day login
// uses Login security Settings via the app module, not FEISHU_* env.
func (l *Package) Register(app *laravel.Registrar) error {
	cfg, err := l.config(app.Env())
	if err != nil {
		return err
	}
	if cfg.ClientID != "" && cfg.ClientSecret != "" {
		app.SocialProvider(social.Provider(cfg.Region), social.OAuth2{
			AuthorizeURL: cfg.AccountsURL + "/open-apis/authen/v1/authorize",
			TokenURL:     cfg.AccountsURL + "/oauth/v3/token",
			Scopes:       cfg.Scopes,
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURI:  cfg.RedirectURI,
			User:         cfg.user,
		})
	}
	app.NotificationChannels(BotChannel)

	return nil
}

// SocialLogins lists providers from New(configure...) only. Login apps are
// configured in Login security; FEISHU_* env is not an install fallback.
func (l *Package) SocialLogins(env *config.Env) []social.Provider {
	if len(l.configure) == 0 {
		return nil
	}
	cfg, err := l.config(env)
	if err != nil || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil
	}
	return []social.Provider{social.Provider(cfg.Region)}
}

func (l *Package) config(env *config.Env) (Config, error) {
	cfg := Config{Region: "feishu"}
	if env != nil {
		cfg.Region = env.String("FEISHU_REGION", "feishu")
	}
	for _, configure := range l.configure {
		configure(&cfg)
	}
	return cfg.Complete()
}

// Complete fills in the region's hosts and the default scopes. It fails on
// an unknown region.
func (cfg Config) Complete() (Config, error) {
	cfg.Region = strings.ToLower(strings.TrimSpace(cmp.Or(cfg.Region, "feishu")))
	accounts, open, ok := hosts(cfg.Region)
	if !ok {
		return Config{}, fmt.Errorf("feishu: FEISHU_REGION is %q: use feishu or lark", cfg.Region)
	}
	cfg.AccountsURL = cmp.Or(cfg.AccountsURL, accounts)
	cfg.OpenURL = cmp.Or(cfg.OpenURL, open)
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"contact:user.email:readonly"}
	}

	return cfg, nil
}

// Regions lists the regions Config.Region accepts.
var Regions = []string{"feishu", "lark"}

func hosts(region string) (accounts, open string, ok bool) {
	switch region {
	case "feishu":
		return "https://accounts.feishu.cn", "https://open.feishu.cn", true
	case "lark":
		return "https://accounts.larksuite.com", "https://open.larksuite.com", true
	}

	return "", "", false
}

func list(value string) []string {
	var out []string
	for item := range strings.SplitSeq(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}

	return out
}

type userInfo struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Name            string `json:"name"`
		AvatarURL       string `json:"avatar_url"`
		OpenID          string `json:"open_id"`
		UnionID         string `json:"union_id"`
		Email           string `json:"email"`
		EnterpriseEmail string `json:"enterprise_email"`
		TenantKey       string `json:"tenant_key"`
	} `json:"data"`
}

// user reads the profile from Feishu's user info API, which answers errors
// with HTTP 200 and a non-zero code...
func (cfg Config) user(ctx context.Context, token social.Token) (*social.Profile, error) {
	res, err := httpclient.Token(token.Access).EnsureSuccessful().Get(ctx, cfg.OpenURL+"/open-apis/authen/v1/user_info")
	if err != nil {
		return nil, err
	}
	info, err := res.JSON[userInfo]()
	if err != nil {
		return nil, err
	}
	if info.Code != 0 {
		return nil, fmt.Errorf("user info returned code %d: %s", info.Code, info.Msg)
	}
	raw, err := res.JSON[map[string]any]()
	if err != nil {
		return nil, err
	}

	user := info.Data
	email := user.EnterpriseEmail
	if email == "" {
		email = user.Email
	}
	trusted := slices.Contains(cfg.TenantKeys, user.TenantKey)
	if email != "" && !trusted {
		slog.WarnContext(ctx, "feishu: not trusting the email of a user outside the trusted organizations", "tenant_key", user.TenantKey)
	}
	data, _ := raw["data"].(map[string]any)

	return &social.Profile{
		ID:            cmp.Or(user.UnionID, user.OpenID),
		Name:          user.Name,
		Email:         email,
		EmailVerified: email != "" && trusted,
		Avatar:        user.AvatarURL,
		Raw:           data,
	}, nil
}
