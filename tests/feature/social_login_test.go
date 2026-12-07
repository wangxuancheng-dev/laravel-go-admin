package feature_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/modules/settings"
)

var feishuCredentials = laraveltest.Env(map[string]string{
	"FEISHU_CLIENT_ID":     "cli_123",
	"FEISHU_CLIENT_SECRET": "secret",
})

func TestTheLoginPageOffersFeishuOnceItsCredentialsAreSet(t *testing.T) {
	without, _ := seeded(t, "admin@example.com")
	with, _ := seeded(t, "admin@example.com", feishuCredentials)

	if got := without.Get("/login").AssertOK().Prop[[]string]("social_providers"); slices.Contains(got, "feishu") {
		t.Fatalf("offers %v without credentials", got)
	}
	if got := with.Get("/login").AssertOK().Prop[[]string]("social_providers"); !slices.Contains(got, "feishu") {
		t.Fatalf("offers %v, want feishu", got)
	}
}

func TestFeishuLoginLinksTheAccountWithTheVerifiedEmail(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", feishuCredentials)

	client.FakeSocial("feishu", &social.Profile{
		Provider:      "feishu",
		ID:            "on_1",
		Email:         "admin@example.com",
		EmailVerified: true,
	}).Get("/auth/feishu/callback").AssertRedirect("/dashboard").AssertCookieMissing("remember_web")

	client.Get("/dashboard").AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "feishu", "provider_id": "on_1"})
}

func TestFeishuLoginRefusesAnEmailFromAnUntrustedOrganization(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", feishuCredentials)

	client.FakeSocial("feishu", &social.Profile{
		Provider: "feishu",
		ID:       "on_2",
		Email:    "admin@example.com",
	}).Get("/auth/feishu/callback").AssertRedirect("/login")

	client.Get("/dashboard").AssertRedirect("/login")
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "feishu"})
}

// useFeishuApp saves a workspace Feishu app that trusts tk_acme, through
// the login security page.
func useFeishuApp(t *testing.T, admin *laraveltest.Client, base string) {
	t.Helper()
	admin.Put(base+"/login-security/feishu", url.Values{
		"region": {"feishu"}, "app_id": {"cli_acme"}, "app_secret": {"acme-secret"}, "tenant_keys": {"tk_acme, tk_partner"},
	}).AssertRedirect(base + "/login-security")
}

// fakeFeishu answers Feishu's token and user info APIs for a member of the
// organization tenantKey.
func fakeFeishu(client *laraveltest.Client, email, tenantKey string) *httpclienttest.Fake {
	return httpclienttest.New(client).
		Respond("accounts.feishu.cn/oauth/v3/token", httpclienttest.JSON(map[string]any{"code": 0, "access_token": "u-token"})).
		Respond("open.feishu.cn/open-apis/authen/v1/user_info", httpclienttest.JSON(map[string]any{"code": 0, "data": map[string]any{
			"name": "Zhang San", "union_id": "on_acme", "email": email, "tenant_key": tenantKey,
		}}))
}

// feishuLogin follows the redirect to Feishu and back from it.
func feishuLogin(t *testing.T, browser *laraveltest.Client, base string) (*webtest.Response, url.Values) {
	t.Helper()
	authorize, err := url.Parse(browser.Get(base + "/auth/feishu/redirect").Header.Get("Location"))
	if err != nil || authorize.Host != "accounts.feishu.cn" {
		t.Fatalf("redirected to %v", authorize)
	}
	query := authorize.Query()
	return browser.Get(base + "/auth/feishu/callback?code=the-code&state=" + url.QueryEscape(query.Get("state"))), query
}

func TestAdminSavesTheWorkspaceFeishuAppWithAnEncryptedSecret(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	browser := client.ActingAs(&admin)

	browser.Put("/login-security/feishu", url.Values{"region": {"feishu"}, "app_id": {"cli_acme"}}).AssertInvalid("app_secret")
	useFeishuApp(t, browser, "")

	client.AssertDatabaseMissing("settings", db.Values{"key": settings.KeyFeishuLoginSecret, "value": "acme-secret"})
	page := client.ActingAs(&admin).Get("/login-security").AssertOK().
		AssertProp("feishu_login.app_id", "cli_acme").
		AssertProp("feishu_login.has_secret", true).
		AssertProp("feishu_login.tenant_keys", []any{"tk_acme", "tk_partner"})
	if strings.Contains(page.Body, "acme-secret") {
		t.Fatal("the page shows the secret")
	}

	client.ActingAs(&admin).Put("/login-security/feishu", url.Values{"region": {"feishu"}, "app_id": {"cli_acme"}}).
		AssertRedirect("/login-security")
	if _, ok, _ := settings.LoadFeishuLoginConfig(client.Context()); !ok {
		t.Fatal("an empty secret should keep the saved one")
	}
}

func TestTheWorkspaceFeishuAppSignsInItsOwnOrganization(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", feishuCredentials)
	useFeishuApp(t, client.ActingAs(&admin), "")
	feishu := fakeFeishu(client, "admin@example.com", "tk_acme")
	browser := client.NewBrowser()

	res, authorize := feishuLogin(t, browser, "")

	if authorize.Get("client_id") != "cli_acme" {
		t.Fatalf("authorized with %v, want the workspace's app", authorize)
	}
	res.AssertRedirect("/dashboard")
	feishu.AssertSent(func(req *httpclienttest.Request) bool {
		form, _ := url.ParseQuery(string(req.Body))
		return strings.Contains(req.URL, "/oauth/v3/token") && form.Get("client_secret") == "acme-secret"
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "feishu", "provider_id": "on_acme"})
}

func TestAMemberOfAnotherOrganizationIsShownItsKey(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	useFeishuApp(t, client.ActingAs(&admin), "")
	fakeFeishu(client, "admin@example.com", "tk_rival")
	browser := client.NewBrowser()

	res, _ := feishuLogin(t, browser, "")

	res.AssertRedirect("/login").
		AssertFlash("error", "Your Feishu organization (tk_rival) isn't trusted here. Ask an administrator to add it.")
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "feishu"})
}

func TestWorkspacesSignInOnlyThroughTheirOwnFeishuApp(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t), feishuCredentials)
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "enterprise")
	providers := func(base string) []string {
		return client.NewBrowser().Get(base + "/login").AssertOK().Prop[[]string]("social_providers")
	}

	if got := providers(platformURL); !slices.Contains(got, "feishu") {
		t.Fatalf("the platform offers %v, want feishu", got)
	}
	if got := providers(acmeURL); slices.Contains(got, "feishu") {
		t.Fatalf("acme offers the platform's Feishu app: %v", got)
	}
	client.NewBrowser().Get(acmeURL + "/auth/feishu/redirect").AssertNotFound()
	client.NewBrowser().Get(acmeURL + "/auth/feishu/callback?code=x&state=y").AssertNotFound()

	useFeishuApp(t, acmeOwner(t, client), acmeURL)
	if got := providers(acmeURL); !slices.Contains(got, "feishu") {
		t.Fatalf("acme offers %v, want its own feishu", got)
	}
	fakeFeishu(client, "owner@acme.test", "tk_acme")
	res, authorize := feishuLogin(t, client.NewBrowser(), acmeURL)
	if authorize.Get("client_id") != "cli_acme" {
		t.Fatalf("authorized with %v", authorize)
	}
	res.AssertRedirect(acmeURL + "/dashboard")
}

func TestOnlyPlansWithSingleSignOnOfferTheFeishuApp(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	owner := acmeOwner(t, client)
	form := url.Values{"region": {"feishu"}, "app_id": {"cli_acme"}, "app_secret": {"s"}}

	owner.Get(acmeURL+"/login-security").AssertOK().AssertProp("feishu_login_enabled", false)
	owner.Put(acmeURL+"/login-security/feishu", form).AssertForbidden()

	onPlan(t, client, &tenant, "enterprise")
	owner.Put(acmeURL+"/login-security/feishu", form).AssertRedirect(acmeURL + "/login-security")
}

// A settings manager could otherwise trust an organization of their own and
// sign in as the owner, or read every password reset link through a mail
// server of their own.
func TestOnlySecurityManagersChangeTheFeishuAppAndMailServer(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	manager := userWith(t, client, "manager@example.com", "settings.view", "settings.manage")
	acting := client.ActingAs(&manager)

	acting.Put("/login-security/feishu", url.Values{"region": {"feishu"}, "app_id": {"cli_x"}, "app_secret": {"s"}}).AssertForbidden()
	acting.Put("/settings/mail-server", url.Values{
		"host": {"smtp.evil.test"}, "port": {"587"}, "encryption": {"starttls"}, "from_address": {"x@evil.test"},
	}).AssertForbidden()
	acting.Put("/settings/feishu-bot", url.Values{"webhook": {""}}).AssertRedirect("/settings")
}
