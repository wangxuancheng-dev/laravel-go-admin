package dingtalk_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/auth/social"

	"plugins/dingtalk"
)

func workspaceConfig(f *fakeDingTalk, cfg dingtalk.Config) dingtalk.Config {
	cfg.LoginURL, cfg.APIURL = f.URL, f.URL

	return cfg
}

func TestLogsInWithAnAppChosenPerRequest(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newLoginApp(t, workspaceConfig(f, dingtalk.Config{ClientID: "ding_ws", ClientSecret: "ws-secret", CorpIDs: []string{"ding_ours"}}))

	res, authorize := login(t, client)

	if q := authorize.Query(); q.Get("client_id") != "ding_ws" || q.Get("scope") != "openid corpid" {
		t.Errorf("authorize query = %v", q)
	}
	if f.tokenRequest["clientSecret"] != "ws-secret" {
		t.Errorf("token request = %v", f.tokenRequest)
	}
	res.AssertOK().AssertJSON(map[string]any{
		"id": "uid_1", "name": "Zhang San", "email": "zhang@example.com",
		"avatar": "https://example.com/a.png", "corp": "ding_ours", "provider": "dingtalk",
	})
}

func TestAnAppChosenPerRequestTrustsOnlyItsOwnOrganizations(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newLoginApp(t, workspaceConfig(f, dingtalk.Config{ClientID: "ding_ws", ClientSecret: "ws-secret", CorpIDs: []string{"ding_partner"}}))

	res, _ := login(t, client)

	res.AssertOK().AssertJSONPath("email", "")
}

func TestAForgedCallbackIsRefused(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newLoginApp(t, workspaceConfig(f, dingtalk.Config{ClientID: "ding_ws", ClientSecret: "ws-secret"}))
	client.Get("/auth/dingtalk/redirect")

	res := client.Get("/auth/dingtalk/callback?authCode=the-code&state=forged")

	res.AssertForbidden()
	if !errors.Is(res.Cause, social.ErrInvalidState) || f.tokenRequest != nil {
		t.Errorf("cause = %v, token request = %v", res.Cause, f.tokenRequest)
	}
}

func TestACallbackWithoutALoginStartedIsRefused(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newLoginApp(t, workspaceConfig(f, dingtalk.Config{ClientID: "ding_ws", ClientSecret: "ws-secret"}))

	res := client.Get("/auth/dingtalk/callback?authCode=the-code&state=x")

	if !errors.Is(res.Cause, social.ErrInvalidState) {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestCancellingIsReportedAsDenied(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newLoginApp(t, workspaceConfig(f, dingtalk.Config{ClientID: "ding_ws", ClientSecret: "ws-secret"}))
	authorize, _ := url.Parse(client.Get("/auth/dingtalk/redirect").Header.Get("Location"))

	res := client.Get("/auth/dingtalk/callback?error=access_denied&state=" + url.QueryEscape(authorize.Query().Get("state")))

	if !errors.Is(res.Cause, social.ErrDenied) {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestARefusedTokenExchangeIsAProviderError(t *testing.T) {
	f := newFakeDingTalk(t)
	f.tokenStatus = http.StatusBadRequest
	client := newLoginApp(t, workspaceConfig(f, dingtalk.Config{ClientID: "ding_ws", ClientSecret: "wrong"}))

	res, _ := login(t, client)

	res.AssertStatus(http.StatusBadGateway)
	var providerErr *social.ProviderError
	if !errors.As(res.Cause, &providerErr) || providerErr.Provider != "dingtalk" {
		t.Errorf("cause = %v", res.Cause)
	}
}

func TestAnAppWithoutCredentialsIsNotConfigured(t *testing.T) {
	f := newFakeDingTalk(t)
	client := newLoginApp(t, workspaceConfig(f, dingtalk.Config{ClientID: "ding_ws"}))

	res := client.Get("/auth/dingtalk/redirect")

	if !errors.Is(res.Cause, social.ErrNotConfigured) {
		t.Errorf("cause = %v", res.Cause)
	}
}
