package wecom

import (
	"crypto/rand"
	"crypto/subtle"
	"net/url"

	"go.laravel.com/auth/social"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// Redirect and [User] run a login with credentials chosen per request: the
// app in the environment ([ConfigFromEnv]) for the platform, or each
// workspace's own WeCom app in a multi-tenant application.
//
// Both use the callback /auth/wecom/callback unless cfg.RedirectURI is set.
func Redirect(r *web.Request, cfg Config) *web.Response {
	cfg = cfg.Complete()
	if !cfg.Enabled() {
		return web.Fail(social.ErrNotConfigured)
	}
	login := pendingLogin{State: rand.Text()}
	r.Session().Put(sessionKey, login)

	query := url.Values{
		"login_type":   {"CorpApp"},
		"appid":        {cfg.CorpID},
		"agentid":      {cfg.AgentID},
		"redirect_uri": {callbackURL(r, cfg)},
		"state":        {login.State},
	}

	return inertia.Location(cfg.LoginURL + "/wwlogin/sso/login?" + query.Encode())
}

// User finishes a login [Redirect] started with the same cfg. Like
// [social.User], it returns [social.ErrInvalidState] for a stale or forged
// callback and a [*social.ProviderError] when WeCom fails. WeCom sends no
// callback when the person cancels.
func User(r *web.Request, cfg Config) (*social.Profile, error) {
	cfg = cfg.Complete()
	login, ok := r.Session().Pull[pendingLogin](sessionKey)
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(login.State)) != 1 {
		return nil, social.ErrInvalidState
	}
	code := query.Get("code")
	if code == "" {
		return nil, social.ErrInvalidState
	}

	profile, err := cfg.user(r, code)
	if err != nil {
		return nil, &social.ProviderError{Provider: Provider, Reason: err.Error()}
	}
	profile.Provider = Provider

	return profile, nil
}

type pendingLogin struct {
	State string `json:"state"`
}

func callbackURL(r *web.Request, cfg Config) string {
	if cfg.RedirectURI != "" {
		return urls.To(r, cfg.RedirectURI)
	}

	return urls.To(r, "/auth/wecom/callback")
}

// sessionKey holds the login between the redirect and its callback.
const sessionKey = "_wecom"
