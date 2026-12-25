package oidc_test

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/internal/safeurl"
	"app/modules/oidc"
	"app/tests"
)

func allowTestOIDCHosts(t *testing.T) {
	t.Helper()
	prev := safeurl.TestingAllow
	safeurl.TestingAllow = func(raw string) bool {
		return strings.HasPrefix(raw, "https://idp.example.test")
	}
	t.Cleanup(func() { safeurl.TestingAllow = prev })
}

func useOIDCApp(t *testing.T, admin *laraveltest.Client, base string) {
	t.Helper()
	admin.Put(base+"/login-security/oidc", url.Values{
		"display_name":  {"Okta"},
		"issuer":        {"https://idp.example.test"},
		"authorize_url": {"https://idp.example.test/oauth2/v1/authorize"},
		"token_url":     {"https://idp.example.test/oauth2/v1/token"},
		"userinfo_url":  {"https://idp.example.test/oauth2/v1/userinfo"},
		"client_id":     {"oidc_acme"},
		"client_secret": {"acme-oidc-secret"},
		"scopes":        {"openid profile email"},
	}).AssertRedirect(base + "/login-security")
}

func fakeOIDC(client *laraveltest.Client, email string, emailVerified bool) *httpclienttest.Fake {
	return httpclienttest.New(client).
		Respond("idp.example.test/.well-known/openid-configuration", httpclienttest.JSON(map[string]any{
			"issuer":                 "https://idp.example.test",
			"authorization_endpoint": "https://idp.example.test/oauth2/v1/authorize",
			"token_endpoint":         "https://idp.example.test/oauth2/v1/token",
			"userinfo_endpoint":      "https://idp.example.test/oauth2/v1/userinfo",
		})).
		Respond("idp.example.test/oauth2/v1/token", httpclienttest.JSON(map[string]any{
			"access_token": "oidc-access-token",
			"token_type":   "Bearer",
		})).
		Respond("idp.example.test/oauth2/v1/userinfo", httpclienttest.JSON(map[string]any{
			"sub":            "sub_acme_1",
			"name":           "Acme User",
			"email":          email,
			"email_verified": emailVerified,
		}))
}

func oidcLogin(t *testing.T, browser *laraveltest.Client, base string) (*webtest.Response, url.Values) {
	t.Helper()
	authorize, err := url.Parse(browser.Get(base + "/auth/oidc/redirect").Header.Get("Location"))
	if err != nil || authorize.Host != "idp.example.test" {
		t.Fatalf("redirected to %v", authorize)
	}
	query := authorize.Query()
	return browser.Get(base + "/auth/oidc/callback?code=the-code&state=" + url.QueryEscape(query.Get("state"))), query
}

func TestTheLoginPageOffersOIDCWithCustomLabelOnceConfigured(t *testing.T) {
	allowTestOIDCHosts(t)
	without, _ := tests.Seeded(t, "admin@example.com")
	if got := without.Get("/login").AssertOK().Prop[[]string]("social_providers"); slices.Contains(got, "oidc") {
		t.Fatalf("offers %v without credentials", got)
	}

	with, admin := tests.Seeded(t, "admin@example.com")
	useOIDCApp(t, with.ActingAs(&admin), "/admin")
	page := with.Get("/login").AssertOK()
	if got := page.Prop[[]string]("social_providers"); !slices.Contains(got, "oidc") {
		t.Fatalf("offers %v, want oidc", got)
	}
	if labels := page.Prop[map[string]string]("social_provider_labels"); labels["oidc"] != "Okta" {
		t.Fatalf("labels = %v, want Okta", labels)
	}
}

func TestOIDCLoginLinksTheAccountWithTheVerifiedEmail(t *testing.T) {
	allowTestOIDCHosts(t)
	client, admin := tests.Seeded(t, "admin@example.com")
	useOIDCApp(t, client.ActingAs(&admin), "/admin")
	api := fakeOIDC(client, "admin@example.com", true)
	browser := client.NewBrowser()

	res, authorize := oidcLogin(t, browser, "")

	if authorize.Get("client_id") != "oidc_acme" || authorize.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorized with %v, want client_id=oidc_acme and S256 PKCE", authorize)
	}
	res.AssertRedirect("/admin/dashboard").AssertCookieMissing("remember_web")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		form, _ := url.ParseQuery(string(req.Body))
		return strings.Contains(req.URL, "/oauth2/v1/token") && form.Get("client_secret") == "acme-oidc-secret"
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "oidc", "provider_id": "sub_acme_1"})
}

func TestOIDCLoginRefusesUnverifiedEmail(t *testing.T) {
	allowTestOIDCHosts(t)
	client, admin := tests.Seeded(t, "admin@example.com")
	useOIDCApp(t, client.ActingAs(&admin), "/admin")
	fakeOIDC(client, "admin@example.com", false)
	browser := client.NewBrowser()

	res, _ := oidcLogin(t, browser, "")

	res.AssertRedirect("/login")
	browser.Get("/admin/dashboard").AssertRedirect("/login")
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "oidc"})
}

func TestAdminSavesOIDCWithEncryptedSecretAndDiscovery(t *testing.T) {
	allowTestOIDCHosts(t)
	client, admin := tests.Seeded(t, "admin@example.com")
	browser := client.ActingAs(&admin)
	fakeOIDC(client, "admin@example.com", true)

	// Discovery endpoint returns parsed endpoints.
	discRes := browser.PostJSON("/admin/login-security/oidc/discover", map[string]string{
		"issuer": "https://idp.example.test",
	}).AssertOK()
	var doc map[string]string
	if err := json.Unmarshal([]byte(discRes.Body), &doc); err != nil {
		t.Fatalf("unmarshal discovery: %v", err)
	}
	if doc["authorization_endpoint"] != "https://idp.example.test/oauth2/v1/authorize" {
		t.Fatalf("discovery doc = %v", doc)
	}

	// SSRF: non-https and loopback URLs are rejected.
	browser.PostJSON("/admin/login-security/oidc/discover", map[string]string{
		"issuer": "http://127.0.0.1:8080",
	}).AssertInvalid("issuer")
	browser.PostJSON("/admin/login-security/oidc/discover", map[string]string{
		"issuer": "https://127.0.0.1:8443",
	}).AssertInvalid("issuer")

	// Missing secret is rejected.
	browser.Put("/admin/login-security/oidc", url.Values{
		"issuer":    {"https://idp.example.test"},
		"client_id": {"oidc_acme"},
	}).AssertInvalid("client_secret")

	// Saving with issuer + client_id + client_secret auto-fills endpoints via discovery.
	browser.Put("/admin/login-security/oidc", url.Values{
		"display_name":  {"Okta"},
		"issuer":        {"https://idp.example.test"},
		"client_id":     {"oidc_acme"},
		"client_secret": {"acme-oidc-secret"},
	}).AssertRedirect("/admin/login-security")

	client.AssertDatabaseMissing("settings", db.Values{"key": oidc.KeyClientSecret, "value": "acme-oidc-secret"})
	page := browser.Get("/admin/login-security").AssertOK()
	login := tests.Section(t, page, "oidc")["login"].(map[string]any)
	if login["client_id"] != "oidc_acme" || login["has_secret"] != true || login["authorize_url"] != "https://idp.example.test/oauth2/v1/authorize" {
		t.Fatalf("login = %v", login)
	}
	if strings.Contains(page.Body, "acme-oidc-secret") {
		t.Fatal("the page leaks the client secret")
	}

	// Saving again without client_secret keeps the existing secret.
	browser.Put("/admin/login-security/oidc", url.Values{
		"display_name":  {"Okta"},
		"issuer":        {"https://idp.example.test"},
		"authorize_url": {"https://idp.example.test/oauth2/v1/authorize"},
		"token_url":     {"https://idp.example.test/oauth2/v1/token"},
		"userinfo_url":  {"https://idp.example.test/oauth2/v1/userinfo"},
		"client_id":     {"oidc_acme"},
	}).AssertRedirect("/admin/login-security")
	if _, ok, _ := oidc.LoadLoginConfig(client.Context()); !ok {
		t.Fatal("an empty secret should keep the saved one")
	}
}

func TestWorkspacesSignInOnlyThroughTheirOwnOIDC(t *testing.T) {
	allowTestOIDCHosts(t)
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	useOIDCApp(t, client.ActingAs(&admin), tests.PlatformURL+"/platform")
	tenant := tests.ProvisionAcme(t, client)
	tests.OnPlan(t, client, &tenant, "enterprise")
	providers := func(base string) []string {
		return client.NewBrowser().Get(base + "/login").AssertOK().Prop[[]string]("social_providers")
	}

	if got := providers(tests.PlatformURL); !slices.Contains(got, "oidc") {
		t.Fatalf("the platform offers %v, want oidc", got)
	}
	if got := providers(tests.AcmeURL); slices.Contains(got, "oidc") {
		t.Fatalf("acme offers the platform's OIDC app: %v", got)
	}
	client.NewBrowser().Get(tests.AcmeURL + "/auth/oidc/redirect").AssertNotFound()

	useOIDCApp(t, tests.AcmeOwner(t, client), tests.AcmeURL+"/admin")
	if got := providers(tests.AcmeURL); !slices.Contains(got, "oidc") {
		t.Fatalf("acme offers %v, want its own oidc", got)
	}
	fakeOIDC(client, "owner@acme.test", true)
	res, _ := oidcLogin(t, client.NewBrowser(), tests.AcmeURL)
	res.AssertRedirect(tests.AcmeURL + "/admin/dashboard")
}

func TestOnlyPlansWithSingleSignOnOfferOIDC(t *testing.T) {
	allowTestOIDCHosts(t)
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tenant := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	form := url.Values{
		"authorize_url": {"https://idp.example.test/oauth2/v1/authorize"},
		"token_url":     {"https://idp.example.test/oauth2/v1/token"},
		"userinfo_url":  {"https://idp.example.test/oauth2/v1/userinfo"},
		"client_id":     {"oidc_acme"},
		"client_secret": {"s"},
	}

	if _, ok := tests.FindSection(owner.Get(tests.AcmeURL+"/admin/login-security").AssertOK(), "oidc"); ok {
		t.Fatal("a plan without single sign-on shows the OIDC section")
	}
	owner.Put(tests.AcmeURL+"/admin/login-security/oidc", form).AssertForbidden()

	tests.OnPlan(t, client, &tenant, "enterprise")
	owner.Put(tests.AcmeURL+"/admin/login-security/oidc", form).AssertRedirect(tests.AcmeURL + "/admin/login-security")
}

func TestOnlySecurityManagersChangeOIDC(t *testing.T) {
	allowTestOIDCHosts(t)
	client, _ := tests.Seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "settings.view", "settings.manage")
	acting := client.ActingAs(&manager)

	acting.Put("/admin/login-security/oidc", url.Values{"client_id": {"oidc_x"}, "client_secret": {"s"}}).AssertForbidden()
	acting.PostJSON("/admin/login-security/oidc/discover", map[string]string{"issuer": "https://idp.example.test"}).AssertForbidden()
}
