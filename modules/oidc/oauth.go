package oidc

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth/social"
	"go.laravel.com/httpclient"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/internal/safeurl"
)

const sessionKey = "_oidc.login"

type discoveryDoc struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
}

func discoveryURL(issuer string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(issuer), "/")
	if strings.HasSuffix(trimmed, "/.well-known/openid-configuration") {
		return trimmed
	}
	return trimmed + "/.well-known/openid-configuration"
}

func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func fetchDiscovery(ctx context.Context, issuer string) (discoveryDoc, error) {
	endpoint := discoveryURL(issuer)
	res, err := httpclient.Accept("application/json").
		Timeout(10*time.Second).
		Transport(safeurl.Transport()).
		CheckRedirect(noRedirect).
		Get(ctx, endpoint)
	if err != nil {
		return discoveryDoc{}, fmt.Errorf("Could not reach the discovery URL.")
	}
	if res.Status < 200 || res.Status >= 300 {
		return discoveryDoc{}, fmt.Errorf("Discovery endpoint returned HTTP %d.", res.Status)
	}
	doc, err := res.JSON[discoveryDoc]()
	if err != nil {
		return discoveryDoc{}, fmt.Errorf("Discovery response is not valid JSON.")
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.UserInfoEndpoint == "" {
		return discoveryDoc{}, fmt.Errorf("Discovery document is missing required endpoints.")
	}
	return doc, nil
}

type pendingLogin struct {
	State       string `json:"state"`
	Verifier    string `json:"verifier"`
	CallbackURL string `json:"callback_url"`
}

func redirect(r *web.Request, cfg Config) *web.Response {
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.AuthorizeURL == "" {
		return web.Fail(social.ErrNotConfigured)
	}
	login := pendingLogin{
		State:       rand.Text(),
		Verifier:    rand.Text() + rand.Text(),
		CallbackURL: urls.To(r, "/auth/"+ProviderName+"/callback"),
	}
	challenge := sha256.Sum256([]byte(login.Verifier))
	u, err := url.Parse(cfg.AuthorizeURL)
	if err != nil {
		return web.Fail(err)
	}
	query := u.Query()
	query.Set("client_id", cfg.ClientID)
	query.Set("redirect_uri", login.CallbackURL)
	query.Set("response_type", "code")
	query.Set("state", login.State)
	query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	query.Set("code_challenge_method", "S256")
	if len(cfg.Scopes) > 0 {
		query.Set("scope", strings.Join(cfg.Scopes, " "))
	}
	u.RawQuery = query.Encode()
	r.Session().Put(sessionKey, login)
	return inertia.Location(u.String())
}

func userProfile(r *web.Request, cfg Config) (*social.Profile, error) {
	login, ok := r.Session().Pull[pendingLogin](sessionKey)
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(login.State)) != 1 {
		return nil, social.ErrInvalidState
	}
	if reason := query.Get("error"); reason != "" {
		if reason == "access_denied" {
			return nil, social.ErrDenied
		}
		return nil, providerError("OIDC provider returned " + reason)
	}
	code := query.Get("code")
	if code == "" {
		return nil, social.ErrInvalidState
	}

	accessToken, err := exchangeCode(r, cfg, login, code)
	if err != nil {
		return nil, err
	}
	return fetchUserInfo(r, cfg, accessToken)
}

func exchangeCode(ctx context.Context, cfg Config, login pendingLogin, code string) (string, error) {
	res, err := httpclient.Form(url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {cfg.ClientID},
		"client_secret": {cfg.ClientSecret},
		"code":          {code},
		"redirect_uri":  {login.CallbackURL},
		"code_verifier": {login.Verifier},
	}).Accept("application/json").
		Timeout(10*time.Second).
		Transport(safeurl.Transport()).
		CheckRedirect(noRedirect).
		Post(ctx, cfg.TokenURL)
	if err != nil {
		return "", providerError("couldn't reach the token endpoint: " + err.Error())
	}
	issued, err := res.JSON[struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}]()
	if err != nil || issued.AccessToken == "" {
		reason := strings.TrimSpace(issued.Error + " " + issued.Description)
		if reason == "" {
			reason = fmt.Sprintf("HTTP %d", res.Status)
		}
		return "", providerError("token exchange failed: " + reason)
	}
	return issued.AccessToken, nil
}

func fetchUserInfo(ctx context.Context, cfg Config, accessToken string) (*social.Profile, error) {
	res, err := httpclient.Token(accessToken).
		Accept("application/json").
		Timeout(10*time.Second).
		Transport(safeurl.Transport()).
		CheckRedirect(noRedirect).
		Get(ctx, cfg.UserInfoURL)
	if err != nil {
		return nil, providerError("couldn't reach the userinfo endpoint: " + err.Error())
	}
	if res.Status < 200 || res.Status >= 300 {
		return nil, providerError(fmt.Sprintf("userinfo endpoint returned HTTP %d", res.Status))
	}
	raw, err := res.JSON[map[string]any]()
	if err != nil {
		return nil, providerError("userinfo response is not valid JSON")
	}
	sub := stringClaim(raw, "sub")
	if sub == "" {
		return nil, providerError("userinfo response is missing sub")
	}
	email := stringClaim(raw, "email")
	emailVerified, _ := raw["email_verified"].(bool)
	name := cmp.Or(stringClaim(raw, "name"), stringClaim(raw, "preferred_username"), email)
	avatar := stringClaim(raw, "picture")
	return &social.Profile{
		Provider:      social.Provider(ProviderName),
		ID:            sub,
		Name:          name,
		Email:         email,
		EmailVerified: emailVerified,
		Avatar:        avatar,
		Raw:           raw,
	}, nil
}

func stringClaim(raw map[string]any, key string) string {
	v, _ := raw[key].(string)
	return strings.TrimSpace(v)
}

func providerError(reason string) *social.ProviderError {
	return &social.ProviderError{Provider: social.Provider(ProviderName), Reason: reason}
}
