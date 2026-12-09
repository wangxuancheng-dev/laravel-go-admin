// Package wecom connects a Laravel for Go application to WeCom (Enterprise
// WeChat): "Continue with WeCom" QR login for one corporation's self-built
// app, and a notification channel that posts to group bots (see BotChannel).
// Install it by listing it in the application's options:
//
//	laravel.Options{
//		Packages: []laravel.Package{wecom.New()},
//	}
//
// Day-to-day login apps are configured in Login security (Settings). Its
// callback URL is /auth/wecom/callback, and the app's trusted domain in the
// WeCom console must be the application's host. WECOM_* env is not an
// install fallback; [ConfigFromEnv] remains for package tests.
//
// WeCom's login isn't OAuth2 in the framework's sense: the code is traded for
// a user ID through an access token obtained with the app's secret, so the
// package registers no social provider. It runs the flow itself with
// [Redirect] and [User] for each request's app.
//
// WeCom email addresses are typed in by the corporation's administrators, not
// verified by WeCom. The app's token only ever serves its own corporation, so
// the package reports an address as verified only when [Config.TrustEmail] is
// set, which the host module sets for a saved Login security app.
package wecom

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
)

// Provider names the social provider, and so the callback path.
const Provider social.Provider = "wecom"

// Config holds the package's settings, read from the environment by
// [ConfigFromEnv] and then changed by its configure functions.
type Config struct {
	CorpID  string
	AgentID string
	// Secret is the self-built app's secret.
	Secret string
	// RedirectURI overrides the default /auth/wecom/callback.
	RedirectURI string
	// TrustEmail reports addresses from this corporation as verified.
	TrustEmail bool
	// LoginURL and APIURL override WeCom's hosts, such as for tests.
	LoginURL string
	APIURL   string
}

// Enabled reports whether the app can sign anyone in.
func (cfg Config) Enabled() bool {
	return cfg.CorpID != "" && cfg.AgentID != "" && cfg.Secret != ""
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
// are configured in Login security; WECOM_* env is not an install fallback.
func (l *Package) SocialLogins(env *config.Env) []social.Provider {
	if len(l.configure) == 0 {
		return nil
	}
	if !l.config(env).Enabled() {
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
// Day-to-day login does not read WECOM_* as a Settings fallback.
func ConfigFromEnv(env *config.Env) Config {
	return Config{
		CorpID:      env.String("WECOM_CORP_ID", ""),
		AgentID:     env.String("WECOM_AGENT_ID", ""),
		Secret:      env.String("WECOM_SECRET", ""),
		RedirectURI: env.String("WECOM_REDIRECT_URI", ""),
		TrustEmail:  env.Bool("WECOM_TRUST_EMAIL", false),
	}.Complete()
}

// Complete fills in WeCom's hosts.
func (cfg Config) Complete() Config {
	cfg.LoginURL = cmp.Or(cfg.LoginURL, "https://login.work.weixin.qq.com")
	cfg.APIURL = cmp.Or(cfg.APIURL, "https://qyapi.weixin.qq.com")

	return cfg
}

// apiError is WeCom's refusal: an errcode in a 200 body.
type apiError struct {
	Code    int    `json:"errcode"`
	Message string `json:"errmsg"`
}

func (e apiError) err() error {
	if e.Code == 0 {
		return nil
	}

	return fmt.Errorf("code %d: %s", e.Code, e.Message)
}

type tokenResponse struct {
	apiError
	AccessToken string `json:"access_token"`
}

type userTicket struct {
	apiError
	UserID string `json:"userid"`
	// OpenID is set instead of UserID for someone outside the corporation.
	OpenID string `json:"openid"`
}

type userDetail struct {
	apiError
	UserID  string `json:"userid"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	Email   string `json:"email"`
	BizMail string `json:"biz_mail"`
}

// accessToken trades the app's secret for the token the other calls need.
func (cfg Config) accessToken(ctx context.Context) (string, error) {
	res, err := httpclient.EnsureSuccessful().Get(ctx, cfg.APIURL+"/cgi-bin/gettoken?"+url.Values{
		"corpid": {cfg.CorpID}, "corpsecret": {cfg.Secret},
	}.Encode())
	if err != nil {
		return "", err
	}
	token, err := res.JSON[tokenResponse]()
	if err != nil {
		return "", err
	}
	if err := token.err(); err != nil {
		return "", err
	}
	if token.AccessToken == "" {
		return "", errors.New("the token response has no access_token")
	}

	return token.AccessToken, nil
}

// user finds who the login code belongs to, then reads their profile.
func (cfg Config) user(ctx context.Context, code string) (*social.Profile, error) {
	token, err := cfg.accessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("couldn't get an access token: %w", err)
	}
	res, err := httpclient.EnsureSuccessful().Get(ctx, cfg.APIURL+"/cgi-bin/auth/getuserinfo?"+url.Values{
		"access_token": {token}, "code": {code},
	}.Encode())
	if err != nil {
		return nil, err
	}
	who, err := res.JSON[userTicket]()
	if err != nil {
		return nil, err
	}
	if err := who.err(); err != nil {
		return nil, err
	}
	if who.UserID == "" {
		return nil, errors.New("the person isn't a member of the corporation")
	}

	res, err = httpclient.EnsureSuccessful().Get(ctx, cfg.APIURL+"/cgi-bin/user/get?"+url.Values{
		"access_token": {token}, "userid": {who.UserID},
	}.Encode())
	if err != nil {
		return nil, err
	}
	detail, err := res.JSON[userDetail]()
	if err != nil {
		return nil, err
	}
	if err := detail.err(); err != nil {
		return nil, err
	}
	raw, err := res.JSON[map[string]any]()
	if err != nil {
		return nil, err
	}
	raw["corp_id"] = cfg.CorpID

	email := strings.TrimSpace(cmp.Or(detail.BizMail, detail.Email))

	return &social.Profile{
		ID:            cfg.CorpID + ":" + who.UserID,
		Name:          cmp.Or(detail.Name, who.UserID),
		Email:         email,
		EmailVerified: email != "" && cfg.TrustEmail,
		Avatar:        detail.Avatar,
		Raw:           raw,
	}, nil
}
