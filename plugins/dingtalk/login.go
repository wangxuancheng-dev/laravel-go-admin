package dingtalk

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"net/url"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/httpclient"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// Redirect and [User] run a login with credentials chosen per request: the
// app in the environment ([ConfigFromEnv]) for the platform, or each
// workspace's own DingTalk app in a multi-tenant application. cfg's hosts
// and scopes default as [Config.Complete] fills them.
//
// Both use the callback /auth/dingtalk/callback unless cfg.RedirectURI is set.
func Redirect(r *web.Request, cfg Config) *web.Response {
	cfg = cfg.Complete()
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return web.Fail(social.ErrNotConfigured)
	}
	login := pendingLogin{State: rand.Text(), CallbackURL: callbackURL(r, cfg)}
	query := url.Values{
		"client_id":     {cfg.ClientID},
		"redirect_uri":  {login.CallbackURL},
		"response_type": {"code"},
		"scope":         {strings.Join(cfg.Scopes, " ")},
		"state":         {login.State},
		"prompt":        {"consent"},
	}
	r.Session().Put(sessionKey, login)

	return inertia.Location(cfg.LoginURL + "/oauth2/auth?" + query.Encode())
}

// User finishes a login [Redirect] started with the same cfg. Like
// [social.User], it returns [social.ErrDenied] when the user cancels,
// [social.ErrInvalidState] for a stale or forged callback, and a
// [*social.ProviderError] when DingTalk fails.
func User(r *web.Request, cfg Config) (*social.Profile, error) {
	cfg = cfg.Complete()
	login, ok := r.Session().Pull[pendingLogin](sessionKey)
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(login.State)) != 1 {
		return nil, social.ErrInvalidState
	}
	if reason := query.Get("error"); reason != "" {
		if reason == "access_denied" {
			return nil, social.ErrDenied
		}
		return nil, cfg.failed("DingTalk returned " + reason + " to the callback")
	}
	// DingTalk names the code authCode in its callback.
	code := query.Get("authCode")
	if code == "" {
		code = query.Get("code")
	}
	if code == "" {
		return nil, social.ErrInvalidState
	}

	issued, err := cfg.exchange(r, code)
	if err != nil {
		return nil, err
	}
	profile, err := cfg.user(r, issued.AccessToken, issued.CorpID)
	if err != nil {
		return nil, cfg.failed(err.Error())
	}
	profile.Provider = Provider

	return profile, nil
}

type pendingLogin struct {
	State       string `json:"state"`
	CallbackURL string `json:"callback_url"`
}

type issuedToken struct {
	AccessToken string `json:"accessToken"`
	CorpID      string `json:"corpId"`
	Code        string `json:"code"`
	Message     string `json:"message"`
}

// exchange trades code for a user access token. DingTalk takes JSON and
// answers a refusal with an HTTP error carrying code and message.
func (cfg Config) exchange(ctx context.Context, code string) (issuedToken, error) {
	res, err := httpclient.JSON(map[string]string{
		"clientId":     cfg.ClientID,
		"clientSecret": cfg.ClientSecret,
		"code":         code,
		"grantType":    "authorization_code",
	}).Post(ctx, cfg.APIURL+"/v1.0/oauth2/userAccessToken")
	if err != nil {
		return issuedToken{}, cfg.failed("couldn't reach the token endpoint: " + err.Error())
	}
	issued, err := res.JSON[issuedToken]()
	if err != nil || issued.AccessToken == "" {
		reason := strings.TrimSpace(issued.Code + " " + issued.Message)
		if reason == "" {
			reason = fmt.Sprintf("HTTP %d", res.Status)
		}
		return issuedToken{}, cfg.failed("the token exchange failed: " + reason)
	}

	return issued, nil
}

func (cfg Config) failed(reason string) *social.ProviderError {
	return &social.ProviderError{Provider: Provider, Reason: reason}
}

func callbackURL(r *web.Request, cfg Config) string {
	if cfg.RedirectURI != "" {
		return urls.To(r, cfg.RedirectURI)
	}

	return urls.To(r, "/auth/dingtalk/callback")
}

// sessionKey holds the login between the redirect and its callback.
const sessionKey = "_dingtalk"
