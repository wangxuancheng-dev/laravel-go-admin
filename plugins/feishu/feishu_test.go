package feishu_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"plugins/feishu"
)

type fakeFeishu struct {
	*httptest.Server
	tokenRequest url.Values
	user         map[string]any
	code         int
	tokenError   string
}

func newFakeFeishu(t *testing.T) *fakeFeishu {
	f := &fakeFeishu{user: map[string]any{
		"name":       "Zhang San",
		"open_id":    "ou_1",
		"union_id":   "on_1",
		"email":      "zhang@example.com",
		"avatar_url": "https://example.com/a.png",
		"tenant_key": "tk_ours",
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/v3/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.tokenRequest = r.PostForm
		if f.tokenError != "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"code": 20003, "error": f.tokenError, "error_description": "bad code"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "access_token": "u-token", "token_type": "Bearer", "expires_in": 7200})
	})
	mux.HandleFunc("GET /open-apis/authen/v1/user_info", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer u-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if f.code != 0 {
			json.NewEncoder(w).Encode(map[string]any{"code": f.code, "msg": "user resigned"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "success", "data": f.user})
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)

	return f
}

func newApp(t *testing.T, f *fakeFeishu, env map[string]string) *laraveltest.Client {
	t.Helper()
	vars := map[string]string{"SESSION_DRIVER": "memory"}
	for k, v := range env {
		vars[k] = v
	}
	login := feishu.New(func(cfg *feishu.Config) {
		cfg.ClientID = "cli_123"
		cfg.ClientSecret = "secret"
		cfg.TenantKeys = []string{"tk_ours", "tk_partner"}
		cfg.AccountsURL = f.URL
		cfg.OpenURL = f.URL
		if region := vars["FEISHU_REGION"]; region != "" {
			cfg.Region = region
		}
	})

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{login},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/auth/{provider}/redirect", func(r *web.Request) *web.Response {
				return social.Redirect(r, social.Provider(r.PathValue("provider")))
			})
			route.Get("/auth/{provider}/callback", func(r *web.Request) *web.Response {
				profile, err := social.User(r, social.Provider(r.PathValue("provider")))
				if err != nil {
					return web.Fail(err)
				}
				return web.JSON(map[string]any{
					"id":       profile.ID,
					"name":     profile.Name,
					"email":    profile.VerifiedEmail(),
					"avatar":   profile.Avatar,
					"tenant":   profile.Raw["tenant_key"],
					"provider": profile.Provider,
				})
			})
		}},
	}, laraveltest.Env(vars))
}

// login follows the redirect to Feishu and returns the callback's response.
func login(t *testing.T, client *laraveltest.Client, provider string) (*webtest.Response, *url.URL) {
	t.Helper()
	res := client.Get("/auth/" + provider + "/redirect")
	authorize, err := url.Parse(res.Header.Get("Location"))
	if err != nil || authorize.Host == "" {
		t.Fatalf("redirect went to %q (status %d)", res.Header.Get("Location"), res.Status)
	}
	state := authorize.Query().Get("state")

	return client.Get("/auth/" + provider + "/callback?code=the-code&state=" + url.QueryEscape(state)), authorize
}

func TestLogsInWithFeishu(t *testing.T) {
	f := newFakeFeishu(t)
	client := newApp(t, f, nil)

	res, authorize := login(t, client, "feishu")

	if authorize.Path != "/open-apis/authen/v1/authorize" {
		t.Errorf("authorize path = %s", authorize.Path)
	}
	q := authorize.Query()
	if q.Get("client_id") != "cli_123" || q.Get("scope") != "contact:user.email:readonly" || q.Get("code_challenge_method") != "S256" {
		t.Errorf("authorize query = %v", q)
	}
	if q.Get("redirect_uri") != "http://example.com/auth/feishu/callback" {
		t.Errorf("redirect_uri = %s", q.Get("redirect_uri"))
	}
	if f.tokenRequest.Get("code") != "the-code" || f.tokenRequest.Get("client_secret") != "secret" || f.tokenRequest.Get("code_verifier") == "" {
		t.Errorf("token request = %v", f.tokenRequest)
	}
	res.AssertOK().AssertJSON(map[string]any{
		"id":       "on_1",
		"name":     "Zhang San",
		"email":    "zhang@example.com",
		"avatar":   "https://example.com/a.png",
		"tenant":   "tk_ours",
		"provider": "feishu",
	})
}

func TestPrefersTheEnterpriseEmail(t *testing.T) {
	f := newFakeFeishu(t)
	f.user["enterprise_email"] = "zhang@corp.example.com"
	client := newApp(t, f, nil)

	res, _ := login(t, client, "feishu")

	res.AssertOK().AssertJSONPath("email", "zhang@corp.example.com")
}

func TestDoesNotTrustEmailsFromOtherOrganizations(t *testing.T) {
	f := newFakeFeishu(t)
	f.user["tenant_key"] = "tk_someone_else"
	client := newApp(t, f, nil)

	res, _ := login(t, client, "feishu")

	res.AssertOK().AssertJSONPath("email", "").AssertJSONPath("id", "on_1")
}

func TestAFeishuErrorCodeFailsTheLogin(t *testing.T) {
	f := newFakeFeishu(t)
	f.code = 20021
	client := newApp(t, f, nil)

	res, _ := login(t, client, "feishu")

	res.AssertStatus(http.StatusBadGateway)
	var providerErr *social.ProviderError
	if !errors.As(res.Cause, &providerErr) || !strings.Contains(providerErr.Error(), "20021") {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestLarkUsesItsOwnProviderName(t *testing.T) {
	f := newFakeFeishu(t)
	client := newApp(t, f, map[string]string{"FEISHU_REGION": "lark"})

	res, authorize := login(t, client, "lark")

	if got := authorize.Query().Get("redirect_uri"); got != "http://example.com/auth/lark/callback" {
		t.Errorf("redirect_uri = %s", got)
	}
	res.AssertOK().AssertJSONPath("provider", "lark")
	client.Get("/auth/feishu/redirect").AssertNotFound()
}

func TestAnUnknownRegionStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{feishu.New(func(cfg *feishu.Config) { cfg.Region = "mars" })},
	})
	if err == nil || !strings.Contains(err.Error(), "FEISHU_REGION") {
		t.Fatalf("err = %v", err)
	}
}

func TestSocialLoginsListsTheProviderOnlyWhenConfigured(t *testing.T) {
	empty := feishu.New()
	if got := empty.SocialLogins(config.NewEnv(map[string]string{"FEISHU_CLIENT_ID": "a", "FEISHU_CLIENT_SECRET": "b"})); len(got) != 0 {
		t.Errorf("env alone = %v", got)
	}
	login := feishu.New(func(cfg *feishu.Config) {
		cfg.Region, cfg.ClientID, cfg.ClientSecret = "lark", "a", "b"
	})
	got := login.SocialLogins(config.NewEnv(nil))
	if len(got) != 1 || got[0] != "lark" {
		t.Errorf("configured = %v", got)
	}
}
