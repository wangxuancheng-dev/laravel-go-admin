package feishu

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/httpclient"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// Redirect and [User] run a login with credentials chosen per request, such as
// each workspace's own Feishu app in a multi-tenant application. The
// provider the package registers holds one app, fixed at boot; these take
// cfg instead. cfg's hosts and scopes default from its region, as [Config.Complete]
// fills them.
//
// Both use the callback /auth/{region}/callback unless cfg.RedirectURI is set.
func Redirect(r *web.Request, cfg Config) *web.Response {
	cfg, err := cfg.Complete()
	if err != nil {
		return web.Fail(err)
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return web.Fail(social.ErrNotConfigured)
	}
	login := pendingLogin{State: rand.Text(), Verifier: rand.Text() + rand.Text(), CallbackURL: callbackURL(r, cfg)}
	challenge := sha256.Sum256([]byte(login.Verifier))
	query := url.Values{
		"client_id":             {cfg.ClientID},
		"redirect_uri":          {login.CallbackURL},
		"response_type":         {"code"},
		"state":                 {login.State},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	if len(cfg.Scopes) > 0 {
		query.Set("scope", strings.Join(cfg.Scopes, " "))
	}
	r.Session().Put(sessionKey(cfg.Region), login)

	return inertia.Location(cfg.AccountsURL + "/open-apis/authen/v1/authorize?" + query.Encode())
}

// User finishes a login [Redirect] started with the same cfg. Like
// [social.User], it returns [social.ErrDenied] when the user cancels,
// [social.ErrInvalidState] for a stale or forged callback, and a
// [*social.ProviderError] when Feishu fails.
func User(r *web.Request, cfg Config) (*social.Profile, error) {
	cfg, err := cfg.Complete()
	if err != nil {
		return nil, err
	}
	login, ok := r.Session().Pull[pendingLogin](sessionKey(cfg.Region))
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(login.State)) != 1 {
		return nil, social.ErrInvalidState
	}
	if reason := query.Get("error"); reason != "" {
		if reason == "access_denied" {
			return nil, social.ErrDenied
		}
		return nil, cfg.failed("Feishu returned " + reason + " to the callback")
	}
	code := query.Get("code")
	if code == "" {
		return nil, social.ErrInvalidState
	}

	token, err := cfg.exchange(r, login, code)
	if err != nil {
		return nil, err
	}
	profile, err := cfg.user(r, social.Token{Access: token})
	if err != nil {
		return nil, cfg.failed(err.Error())
	}
	profile.Provider = social.Provider(cfg.Region)

	return profile, nil
}

type pendingLogin struct {
	State       string `json:"state"`
	Verifier    string `json:"verifier"`
	CallbackURL string `json:"callback_url"`
}

// exchange trades code for a user access token. Feishu's v3 endpoint takes
// the secret in the form and answers errors with a non-zero code.
func (cfg Config) exchange(ctx context.Context, login pendingLogin, code string) (string, error) {
	res, err := httpclient.Form(url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {cfg.ClientID},
		"client_secret": {cfg.ClientSecret},
		"code":          {code},
		"redirect_uri":  {login.CallbackURL},
		"code_verifier": {login.Verifier},
	}).Post(ctx, cfg.AccountsURL+"/oauth/v3/token")
	if err != nil {
		return "", cfg.failed("couldn't reach the token endpoint: " + err.Error())
	}
	issued, err := res.JSON[struct {
		Code        int    `json:"code"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
		AccessToken string `json:"access_token"`
	}]()
	if err != nil || issued.AccessToken == "" {
		reason := strings.TrimSpace(issued.Error + " " + issued.Description)
		if reason == "" {
			reason = fmt.Sprintf("HTTP %d, code %d", res.Status, issued.Code)
		}
		return "", cfg.failed("the token exchange failed: " + reason)
	}

	return issued.AccessToken, nil
}

func (cfg Config) failed(reason string) *social.ProviderError {
	return &social.ProviderError{Provider: social.Provider(cfg.Region), Reason: reason}
}

func callbackURL(r *web.Request, cfg Config) string {
	if cfg.RedirectURI != "" {
		return urls.To(r, cfg.RedirectURI)
	}

	return urls.To(r, "/auth/"+cfg.Region+"/callback")
}

// sessionKey differs from the registered provider's, so a login started one
// way can't be finished the other.
func sessionKey(region string) string {
	return "_feishu." + region
}
