package feishu_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"plugins/feishu"
)

// newWorkspaceApp logs in through feishu.Redirect and feishu.User with an app
// chosen per request, as a multi-tenant application does, and has no app in
// its environment.
func newWorkspaceApp(t *testing.T, f *fakeFeishu, cfg feishu.Config) *laraveltest.Client {
	t.Helper()
	cfg.AccountsURL, cfg.OpenURL = f.URL, f.URL

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{feishu.New()},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/auth/{provider}/redirect", func(r *web.Request) *web.Response {
				return feishu.Redirect(r, cfg)
			})
			route.Get("/auth/{provider}/callback", func(r *web.Request) *web.Response {
				profile, err := feishu.User(r, cfg)
				if err != nil {
					return web.Fail(err)
				}
				return web.JSON(map[string]any{"id": profile.ID, "email": profile.VerifiedEmail(), "provider": profile.Provider})
			})
		}},
	}, laraveltest.Env(map[string]string{"SESSION_DRIVER": "memory"}))
}

func TestLogsInWithAnAppChosenPerRequest(t *testing.T) {
	f := newFakeFeishu(t)
	client := newWorkspaceApp(t, f, feishu.Config{ClientID: "cli_ws", ClientSecret: "ws-secret", TenantKeys: []string{"tk_ours"}})

	res, authorize := login(t, client, "feishu")

	q := authorize.Query()
	if q.Get("client_id") != "cli_ws" || q.Get("scope") != "contact:user.email:readonly" || q.Get("code_challenge_method") != "S256" {
		t.Errorf("authorize query = %v", q)
	}
	if f.tokenRequest.Get("client_secret") != "ws-secret" || f.tokenRequest.Get("code_verifier") == "" ||
		f.tokenRequest.Get("redirect_uri") != "http://example.com/auth/feishu/callback" {
		t.Errorf("token request = %v", f.tokenRequest)
	}
	res.AssertOK().AssertJSON(map[string]any{"id": "on_1", "email": "zhang@example.com", "provider": "feishu"})
}

func TestAnAppChosenPerRequestTrustsOnlyItsOwnOrganizations(t *testing.T) {
	f := newFakeFeishu(t)
	client := newWorkspaceApp(t, f, feishu.Config{ClientID: "cli_ws", ClientSecret: "ws-secret", TenantKeys: []string{"tk_partner"}})

	res, _ := login(t, client, "feishu")

	res.AssertOK().AssertJSONPath("email", "")
}

func TestAForgedCallbackIsRefused(t *testing.T) {
	f := newFakeFeishu(t)
	client := newWorkspaceApp(t, f, feishu.Config{ClientID: "cli_ws", ClientSecret: "ws-secret"})
	client.Get("/auth/feishu/redirect")

	res := client.Get("/auth/feishu/callback?code=the-code&state=forged")

	res.AssertForbidden()
	if !errors.Is(res.Cause, social.ErrInvalidState) || f.tokenRequest != nil {
		t.Errorf("cause = %v, token request = %v", res.Cause, f.tokenRequest)
	}
}

func TestCancellingIsReportedAsDenied(t *testing.T) {
	f := newFakeFeishu(t)
	client := newWorkspaceApp(t, f, feishu.Config{ClientID: "cli_ws", ClientSecret: "ws-secret"})
	authorize, _ := url.Parse(client.Get("/auth/feishu/redirect").Header.Get("Location"))

	res := client.Get("/auth/feishu/callback?error=access_denied&state=" + url.QueryEscape(authorize.Query().Get("state")))

	if !errors.Is(res.Cause, social.ErrDenied) {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestARefusedTokenExchangeIsAProviderError(t *testing.T) {
	f := newFakeFeishu(t)
	f.tokenError = "invalid_grant"
	client := newWorkspaceApp(t, f, feishu.Config{ClientID: "cli_ws", ClientSecret: "wrong"})

	res, _ := login(t, client, "feishu")

	res.AssertStatus(http.StatusBadGateway)
	var providerErr *social.ProviderError
	if !errors.As(res.Cause, &providerErr) || providerErr.Provider != "feishu" {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestAnAppWithoutCredentialsIsNotFound(t *testing.T) {
	f := newFakeFeishu(t)
	client := newWorkspaceApp(t, f, feishu.Config{ClientID: "cli_ws"})

	client.Get("/auth/feishu/redirect").AssertNotFound()
}
