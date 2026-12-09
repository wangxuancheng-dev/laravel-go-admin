package dingtalk_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"plugins/dingtalk"
)

type fakeDingTalk struct {
	*httptest.Server
	tokenRequest map[string]string
	tokenStatus  int
	corpID       string
	user         map[string]any
	userStatus   int
}

func newFakeDingTalk(t *testing.T) *fakeDingTalk {
	f := &fakeDingTalk{corpID: "ding_ours", user: map[string]any{
		"nick":      "Zhang San",
		"openId":    "oid_1",
		"unionId":   "uid_1",
		"email":     "zhang@example.com",
		"avatarUrl": "https://example.com/a.png",
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1.0/oauth2/userAccessToken", func(w http.ResponseWriter, r *http.Request) {
		f.tokenRequest = map[string]string{}
		json.NewDecoder(r.Body).Decode(&f.tokenRequest)
		if f.tokenStatus != 0 {
			w.WriteHeader(f.tokenStatus)
			json.NewEncoder(w).Encode(map[string]any{"code": "InvalidAuthenticationCode", "message": "bad code", "requestid": "r1"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"accessToken": "u-token", "refreshToken": "r-token", "expireIn": 7200, "corpId": f.corpID})
	})
	mux.HandleFunc("GET /v1.0/contact/users/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-acs-dingtalk-access-token") != "u-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if f.userStatus != 0 {
			w.WriteHeader(f.userStatus)
			json.NewEncoder(w).Encode(map[string]any{"code": "Forbidden.AccessDenied.AccessTokenPermissionDenied", "message": "no permission"})
			return
		}
		json.NewEncoder(w).Encode(f.user)
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)

	return f
}

// newApp signs in through dingtalk.Redirect and dingtalk.User with the app
// in env, as the platform console does.
func newApp(t *testing.T, f *fakeDingTalk, env map[string]string) *laraveltest.Client {
	t.Helper()
	vars := map[string]string{
		"SESSION_DRIVER":         "memory",
		"DINGTALK_CLIENT_ID":     "ding123",
		"DINGTALK_CLIENT_SECRET": "secret",
		"DINGTALK_CORP_IDS":      "ding_ours, ding_partner",
	}
	for k, v := range env {
		vars[k] = v
	}
	cfg := dingtalk.ConfigFromEnv(config.NewEnv(vars))
	cfg.LoginURL, cfg.APIURL = f.URL, f.URL

	return newLoginApp(t, cfg)
}

func newLoginApp(t *testing.T, cfg dingtalk.Config) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{dingtalk.New()},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/auth/dingtalk/redirect", func(r *web.Request) *web.Response {
				return dingtalk.Redirect(r, cfg)
			})
			route.Get("/auth/dingtalk/callback", func(r *web.Request) *web.Response {
				profile, err := dingtalk.User(r, cfg)
				if err != nil {
					return web.Fail(err)
				}
				return web.JSON(map[string]any{
					"id":       profile.ID,
					"name":     profile.Name,
					"email":    profile.VerifiedEmail(),
					"avatar":   profile.Avatar,
					"corp":     profile.Raw["corp_id"],
					"provider": profile.Provider,
				})
			})
		}},
	}, laraveltest.Env(map[string]string{"SESSION_DRIVER": "memory"}))
}

// login follows the redirect to DingTalk and returns the callback's response.
func login(t *testing.T, client *laraveltest.Client) (*webtest.Response, *url.URL) {
	t.Helper()
	res := client.Get("/auth/dingtalk/redirect")
	authorize, err := url.Parse(res.Header.Get("Location"))
	if err != nil || authorize.Host == "" {
		t.Fatalf("redirect went to %q (status %d)", res.Header.Get("Location"), res.Status)
	}
	state := authorize.Query().Get("state")

	return client.Get("/auth/dingtalk/callback?authCode=the-code&state=" + url.QueryEscape(state)), authorize
}

func TestLogsInWithDingTalk(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newApp(t, f, nil)

	res, authorize := login(t, client)

	if authorize.Path != "/oauth2/auth" {
		t.Errorf("authorize path = %s", authorize.Path)
	}
	q := authorize.Query()
	if q.Get("client_id") != "ding123" || q.Get("scope") != "openid corpid" || q.Get("response_type") != "code" || q.Get("prompt") != "consent" {
		t.Errorf("authorize query = %v", q)
	}
	if q.Get("redirect_uri") != "http://example.com/auth/dingtalk/callback" {
		t.Errorf("redirect_uri = %s", q.Get("redirect_uri"))
	}
	want := map[string]string{"clientId": "ding123", "clientSecret": "secret", "code": "the-code", "grantType": "authorization_code"}
	if len(f.tokenRequest) != len(want) {
		t.Errorf("token request = %v", f.tokenRequest)
	}
	for k, v := range want {
		if f.tokenRequest[k] != v {
			t.Errorf("token request = %v", f.tokenRequest)
		}
	}
	res.AssertOK().AssertJSON(map[string]any{
		"id":       "uid_1",
		"name":     "Zhang San",
		"email":    "zhang@example.com",
		"avatar":   "https://example.com/a.png",
		"corp":     "ding_ours",
		"provider": "dingtalk",
	})
}

func TestAcceptsTheCodeParameterToo(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newApp(t, f, nil)
	authorize, _ := url.Parse(client.Get("/auth/dingtalk/redirect").Header.Get("Location"))

	res := client.Get("/auth/dingtalk/callback?code=the-code&state=" + url.QueryEscape(authorize.Query().Get("state")))

	res.AssertOK().AssertJSONPath("id", "uid_1")
}

func TestFallsBackToTheOpenID(t *testing.T) {
	f := newFakeDingTalk(t)
	delete(f.user, "unionId")
	client := newApp(t, f, nil)

	res, _ := login(t, client)

	res.AssertOK().AssertJSONPath("id", "oid_1")
}

func TestDoesNotTrustEmailsFromOtherOrganizations(t *testing.T) {
	f := newFakeDingTalk(t)
	f.corpID = "ding_someone_else"
	client := newApp(t, f, nil)

	res, _ := login(t, client)

	res.AssertOK().AssertJSONPath("email", "").AssertJSONPath("id", "uid_1")
}

func TestDoesNotTrustEmailsWithoutACorpID(t *testing.T) {
	f := newFakeDingTalk(t)
	f.corpID = ""
	client := newApp(t, f, nil)

	res, _ := login(t, client)

	res.AssertOK().AssertJSONPath("email", "")
}

func TestARefusedProfileFailsTheLogin(t *testing.T) {
	f := newFakeDingTalk(t)
	f.userStatus = http.StatusForbidden
	client := newApp(t, f, nil)

	res, _ := login(t, client)

	res.AssertStatus(http.StatusBadGateway)
	var providerErr *social.ProviderError
	if !errors.As(res.Cause, &providerErr) || providerErr.Provider != "dingtalk" {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestEnvSettingsOverrideTheDefaults(t *testing.T) {
	cfg := dingtalk.ConfigFromEnv(config.NewEnv(map[string]string{
		"DINGTALK_SCOPES":       "openid",
		"DINGTALK_REDIRECT_URI": "/back",
		"DINGTALK_CORP_IDS":     " a, ,b ",
	}))

	if !slices.Equal(cfg.Scopes, []string{"openid"}) || cfg.RedirectURI != "/back" || !slices.Equal(cfg.CorpIDs, []string{"a", "b"}) {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.LoginURL != "https://login.dingtalk.com" || cfg.APIURL != "https://api.dingtalk.com" {
		t.Errorf("hosts = %s, %s", cfg.LoginURL, cfg.APIURL)
	}
}

func TestSocialLoginsListsTheProviderOnlyWhenConfigured(t *testing.T) {
	empty := dingtalk.New()
	if got := empty.SocialLogins(config.NewEnv(map[string]string{"DINGTALK_CLIENT_ID": "a", "DINGTALK_CLIENT_SECRET": "b"})); len(got) != 0 {
		t.Errorf("env alone = %v", got)
	}
	login := dingtalk.New(func(cfg *dingtalk.Config) {
		cfg.ClientID, cfg.ClientSecret = "a", "b"
	})
	got := login.SocialLogins(config.NewEnv(nil))
	if len(got) != 1 || got[0] != "dingtalk" {
		t.Errorf("configured = %v", got)
	}
}
