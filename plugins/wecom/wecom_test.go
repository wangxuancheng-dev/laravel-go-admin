package wecom_test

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

	"plugins/wecom"
)

type fakeWeCom struct {
	*httptest.Server
	tokenQuery url.Values
	tokenCode  int
	who        map[string]any
	user       map[string]any
}

func newFakeWeCom(t *testing.T) *fakeWeCom {
	f := &fakeWeCom{
		who: map[string]any{"errcode": 0, "errmsg": "ok", "userid": "zhangsan"},
		user: map[string]any{
			"errcode": 0, "errmsg": "ok", "userid": "zhangsan", "name": "Zhang San",
			"email": "zhang@example.com", "avatar": "https://example.com/a.png",
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cgi-bin/gettoken", func(w http.ResponseWriter, r *http.Request) {
		f.tokenQuery = r.URL.Query()
		if f.tokenCode != 0 {
			json.NewEncoder(w).Encode(map[string]any{"errcode": f.tokenCode, "errmsg": "invalid corpsecret"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "errmsg": "ok", "access_token": "tok", "expires_in": 7200})
	})
	mux.HandleFunc("GET /cgi-bin/auth/getuserinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("access_token") != "tok" || r.URL.Query().Get("code") != "the-code" {
			json.NewEncoder(w).Encode(map[string]any{"errcode": 40029, "errmsg": "invalid code"})
			return
		}
		json.NewEncoder(w).Encode(f.who)
	})
	mux.HandleFunc("GET /cgi-bin/user/get", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("userid") != "zhangsan" {
			json.NewEncoder(w).Encode(map[string]any{"errcode": 60111, "errmsg": "userid not found"})
			return
		}
		json.NewEncoder(w).Encode(f.user)
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)

	return f
}

func workspaceConfig(f *fakeWeCom, cfg wecom.Config) wecom.Config {
	cfg.LoginURL, cfg.APIURL = f.URL, f.URL

	return cfg
}

const appSecret = "s3cr3t-value"

func appConfig() wecom.Config {
	return wecom.Config{CorpID: "ww_corp", AgentID: "1000002", Secret: appSecret, TrustEmail: true}
}

func newLoginApp(t *testing.T, cfg wecom.Config) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{wecom.New()},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/auth/wecom/redirect", func(r *web.Request) *web.Response {
				return wecom.Redirect(r, cfg)
			})
			route.Get("/auth/wecom/callback", func(r *web.Request) *web.Response {
				profile, err := wecom.User(r, cfg)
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

// login follows the redirect to WeCom and returns the callback's response.
func login(t *testing.T, client *laraveltest.Client) (*webtest.Response, *url.URL) {
	t.Helper()
	res := client.Get("/auth/wecom/redirect")
	authorize, err := url.Parse(res.Header.Get("Location"))
	if err != nil || authorize.Host == "" {
		t.Fatalf("redirect went to %q (status %d)", res.Header.Get("Location"), res.Status)
	}
	state := authorize.Query().Get("state")

	return client.Get("/auth/wecom/callback?code=the-code&state=" + url.QueryEscape(state)), authorize
}

func TestLogsInWithWeCom(t *testing.T) {
	f := newFakeWeCom(t)
	client := newLoginApp(t, workspaceConfig(f, appConfig()))

	res, authorize := login(t, client)

	if authorize.Path != "/wwlogin/sso/login" {
		t.Errorf("authorize path = %s", authorize.Path)
	}
	q := authorize.Query()
	if q.Get("login_type") != "CorpApp" || q.Get("appid") != "ww_corp" || q.Get("agentid") != "1000002" ||
		q.Get("redirect_uri") != "http://example.com/auth/wecom/callback" {
		t.Errorf("authorize query = %v", q)
	}
	if f.tokenQuery.Get("corpid") != "ww_corp" || f.tokenQuery.Get("corpsecret") != appSecret {
		t.Errorf("token query = %v", f.tokenQuery)
	}
	res.AssertOK().AssertJSON(map[string]any{
		"id": "ww_corp:zhangsan", "name": "Zhang San", "email": "zhang@example.com",
		"avatar": "https://example.com/a.png", "corp": "ww_corp", "provider": "wecom",
	})
}

func TestEmailIsOnlyTrustedWhenTheAppSaysSo(t *testing.T) {
	f := newFakeWeCom(t)
	cfg := appConfig()
	cfg.TrustEmail = false
	client := newLoginApp(t, workspaceConfig(f, cfg))

	res, _ := login(t, client)

	res.AssertOK().AssertJSONPath("email", "").AssertJSONPath("id", "ww_corp:zhangsan")
}

func TestPrefersTheBusinessMail(t *testing.T) {
	f := newFakeWeCom(t)
	f.user["biz_mail"] = "zhang@corp.example"
	client := newLoginApp(t, workspaceConfig(f, appConfig()))

	res, _ := login(t, client)

	res.AssertOK().AssertJSONPath("email", "zhang@corp.example")
}

func TestSomeoneOutsideTheCorporationIsRefused(t *testing.T) {
	f := newFakeWeCom(t)
	f.who = map[string]any{"errcode": 0, "openid": "outsider"}
	client := newLoginApp(t, workspaceConfig(f, appConfig()))

	res, _ := login(t, client)

	res.AssertStatus(http.StatusBadGateway)
}

func TestAForgedCallbackIsRefused(t *testing.T) {
	f := newFakeWeCom(t)
	client := newLoginApp(t, workspaceConfig(f, appConfig()))
	client.Get("/auth/wecom/redirect")

	res := client.Get("/auth/wecom/callback?code=the-code&state=forged")

	res.AssertForbidden()
	if !errors.Is(res.Cause, social.ErrInvalidState) || f.tokenQuery != nil {
		t.Errorf("cause = %v, token query = %v", res.Cause, f.tokenQuery)
	}
}

func TestACallbackWithoutALoginStartedIsRefused(t *testing.T) {
	f := newFakeWeCom(t)
	client := newLoginApp(t, workspaceConfig(f, appConfig()))

	res := client.Get("/auth/wecom/callback?code=the-code&state=x")

	if !errors.Is(res.Cause, social.ErrInvalidState) {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestARefusedSecretIsAProviderErrorThatHidesIt(t *testing.T) {
	f := newFakeWeCom(t)
	f.tokenCode = 40001
	client := newLoginApp(t, workspaceConfig(f, appConfig()))

	res, _ := login(t, client)

	res.AssertStatus(http.StatusBadGateway)
	var providerErr *social.ProviderError
	if !errors.As(res.Cause, &providerErr) || providerErr.Provider != "wecom" {
		t.Fatalf("cause = %v", res.Cause)
	}
	if got := providerErr.Error(); strings.Contains(got, appSecret) {
		t.Errorf("error leaks the secret: %s", got)
	}
}

func TestAnAppWithoutCredentialsIsNotConfigured(t *testing.T) {
	f := newFakeWeCom(t)
	client := newLoginApp(t, workspaceConfig(f, wecom.Config{CorpID: "ww_corp"}))

	res := client.Get("/auth/wecom/redirect")

	if !errors.Is(res.Cause, social.ErrNotConfigured) {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestEnvSettings(t *testing.T) {
	cfg := wecom.ConfigFromEnv(config.NewEnv(map[string]string{
		"WECOM_CORP_ID": "c", "WECOM_AGENT_ID": "7", "WECOM_SECRET": "s",
		"WECOM_REDIRECT_URI": "/back", "WECOM_TRUST_EMAIL": "true",
	}))

	if cfg.CorpID != "c" || cfg.AgentID != "7" || cfg.Secret != "s" || cfg.RedirectURI != "/back" || !cfg.TrustEmail {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.LoginURL != "https://login.work.weixin.qq.com" || cfg.APIURL != "https://qyapi.weixin.qq.com" {
		t.Errorf("hosts = %s, %s", cfg.LoginURL, cfg.APIURL)
	}
}

func TestSocialLoginsListsTheProviderOnlyWhenConfigured(t *testing.T) {
	login := wecom.New()
	env := func(vars map[string]string) *config.Env { return config.NewEnv(vars) }

	if got := login.SocialLogins(env(map[string]string{})); len(got) != 0 {
		t.Errorf("unconfigured = %v", got)
	}
	if got := login.SocialLogins(env(map[string]string{"WECOM_CORP_ID": "a", "WECOM_SECRET": "b"})); len(got) != 0 {
		t.Errorf("without an agent = %v", got)
	}
	got := login.SocialLogins(env(map[string]string{"WECOM_CORP_ID": "a", "WECOM_AGENT_ID": "1", "WECOM_SECRET": "b"}))
	if len(got) != 1 || got[0] != "wecom" {
		t.Errorf("configured = %v", got)
	}
}
