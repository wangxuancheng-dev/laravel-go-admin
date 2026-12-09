// Package dingtalk connects a Laravel for Go application to DingTalk:
// "Continue with DingTalk" social login, and a notification channel that
// posts to custom group bots (see BotChannel). Install it by listing it in
// the application's options:
//
//	laravel.Options{
//		Packages: []laravel.Package{dingtalk.New()},
//	}
//
// Day-to-day login apps are configured in Login security (Settings). Its
// callback URL is /auth/dingtalk/callback. DingTalk's token endpoint takes
// JSON and answers in camelCase, which the framework's social.OAuth2
// provider can't speak, so the package registers no social provider: it
// runs the flow itself with [Redirect] and [User] for each request's app.
// DINGTALK_* env is not an install fallback; [ConfigFromEnv] remains for
// package tests that build a Config by hand.
//
// DingTalk email addresses are typed in by each organization's administrators,
// not verified by DingTalk, so the package reports an address as verified
// only for the organizations (corp IDs) listed on the saved app.
package dingtalk

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
)

// Provider names the social provider, and so the callback path.
const Provider social.Provider = "dingtalk"

// Config holds the package's settings, read from the environment by
// [ConfigFromEnv] and then changed by its configure functions.
type Config struct {
	ClientID     string
	ClientSecret string
	// RedirectURI overrides the default /auth/dingtalk/callback.
	RedirectURI string
	// Scopes asks for permissions. The default, openid and corpid, returns
	// the user's profile and the corp ID that CorpIDs trusts; enable the
	// email permission for the app in the DingTalk developer console too.
	Scopes []string
	// CorpIDs lists the organizations whose email addresses are trusted.
	CorpIDs []string
	// LoginURL and APIURL override DingTalk's hosts, such as for tests.
	LoginURL string
	APIURL   string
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

// Register registers the group bot channel.
func (l *Package) Register(app *laravel.Registrar) error {
	app.NotificationChannels(BotChannel)

	return nil
}

// SocialLogins lists the provider from New(configure...) only. Login apps
// are configured in Login security; DINGTALK_* env is not an install fallback.
func (l *Package) SocialLogins(env *config.Env) []social.Provider {
	if len(l.configure) == 0 {
		return nil
	}
	cfg := l.config(env)
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil
	}
	return []social.Provider{Provider}
}

func (l *Package) config(env *config.Env) Config {
	cfg := Config{}
	for _, configure := range l.configure {
		configure(&cfg)
	}
	return cfg.Complete()
}

// ConfigFromEnv is kept for tests that build a Config by hand from a map.
// Day-to-day login does not read DINGTALK_* as a Settings fallback.
func ConfigFromEnv(env *config.Env) Config {
	return Config{
		ClientID:     env.String("DINGTALK_CLIENT_ID", ""),
		ClientSecret: env.String("DINGTALK_CLIENT_SECRET", ""),
		RedirectURI:  env.String("DINGTALK_REDIRECT_URI", ""),
		Scopes:       strings.Fields(env.String("DINGTALK_SCOPES", "")),
		CorpIDs:      list(env.String("DINGTALK_CORP_IDS", "")),
	}.Complete()
}

// Complete fills in DingTalk's hosts and the default scopes.
func (cfg Config) Complete() Config {
	cfg.LoginURL = cmp.Or(cfg.LoginURL, "https://login.dingtalk.com")
	cfg.APIURL = cmp.Or(cfg.APIURL, "https://api.dingtalk.com")
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"openid", "corpid"}
	}

	return cfg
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
	Nick      string `json:"nick"`
	AvatarURL string `json:"avatarUrl"`
	OpenID    string `json:"openId"`
	UnionID   string `json:"unionId"`
	Email     string `json:"email"`
}

// user reads the profile from DingTalk's contact API. corpID comes from the
// token response, which the profile API doesn't repeat.
func (cfg Config) user(ctx context.Context, accessToken, corpID string) (*social.Profile, error) {
	res, err := httpclient.Header("x-acs-dingtalk-access-token", accessToken).EnsureSuccessful().
		Get(ctx, cfg.APIURL+"/v1.0/contact/users/me")
	if err != nil {
		return nil, err
	}
	user, err := res.JSON[userInfo]()
	if err != nil {
		return nil, err
	}
	raw, err := res.JSON[map[string]any]()
	if err != nil {
		return nil, err
	}

	trusted := corpID != "" && slices.Contains(cfg.CorpIDs, corpID)
	if user.Email != "" && !trusted {
		slog.WarnContext(ctx, "dingtalk: not trusting the email of a user outside the trusted organizations", "corp_id", corpID)
	}
	raw["corp_id"] = corpID
	if user.OpenID == "" && user.UnionID == "" {
		return nil, errors.New("the profile has no unionId or openId")
	}

	return &social.Profile{
		ID:            cmp.Or(user.UnionID, user.OpenID),
		Name:          user.Nick,
		Email:         user.Email,
		EmailVerified: user.Email != "" && trusted,
		Avatar:        user.AvatarURL,
		Raw:           raw,
	}, nil
}
