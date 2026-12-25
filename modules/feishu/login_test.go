package feishu_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/internal/i18n"
	"app/modules/feishu"
	"app/tests"
)

// useFeishuApp saves a Feishu app that trusts tk_acme, through the login
// security page. base is "/admin" for a single-console install, AcmeURL+"/admin" for a
// workspace, or PlatformURL+"/platform" for the platform console.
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

func TestTheLoginPageOffersFeishuOnceItsCredentialsAreSet(t *testing.T) {
	t.Parallel()
	without, _ := tests.Seeded(t, "admin@example.com")
	if got := without.Get("/login").AssertOK().Prop[[]string]("social_providers"); slices.Contains(got, "feishu") {
		t.Fatalf("offers %v without credentials", got)
	}

	with, admin := tests.Seeded(t, "admin@example.com")
	useFeishuApp(t, with.ActingAs(&admin), "/admin")
	if got := with.Get("/login").AssertOK().Prop[[]string]("social_providers"); !slices.Contains(got, "feishu") {
		t.Fatalf("offers %v, want feishu", got)
	}
}

func TestFeishuLoginLinksTheAccountWithTheVerifiedEmail(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useFeishuApp(t, client.ActingAs(&admin), "/admin")
	api := fakeFeishu(client, "admin@example.com", "tk_acme")
	browser := client.NewBrowser()

	res, authorize := feishuLogin(t, browser, "")

	if authorize.Get("client_id") != "cli_acme" {
		t.Fatalf("authorized with %v, want the saved app", authorize)
	}
	res.AssertRedirect("/admin/dashboard").AssertCookieMissing("remember_web")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		form, _ := url.ParseQuery(string(req.Body))
		return strings.Contains(req.URL, "/oauth/v3/token") && form.Get("client_secret") == "acme-secret"
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "feishu", "provider_id": "on_acme"})
}

func TestFeishuLoginRefusesAnEmailFromAnUntrustedOrganization(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useFeishuApp(t, client.ActingAs(&admin), "/admin")
	fakeFeishu(client, "admin@example.com", "tk_rival")
	browser := client.NewBrowser()

	res, _ := feishuLogin(t, browser, "")

	res.AssertRedirect("/login").
		AssertFlash("error", i18n.En("Your Feishu organization (:org) isn't trusted here. Ask an administrator to add it.", "org", "tk_rival"))
	browser.Get("/admin/dashboard").AssertRedirect("/login")
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "feishu"})
}

func TestAdminSavesTheWorkspaceFeishuAppWithAnEncryptedSecret(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	browser := client.ActingAs(&admin)

	browser.Put("/admin/login-security/feishu", url.Values{"region": {"feishu"}, "app_id": {"cli_acme"}}).AssertInvalid("app_secret")
	useFeishuApp(t, browser, "/admin")

	client.AssertDatabaseMissing("settings", db.Values{"key": feishu.KeyLoginSecret, "value": "acme-secret"})
	page := client.ActingAs(&admin).Get("/admin/login-security").AssertOK()
	login := tests.Section(t, page, "feishu")["login"].(map[string]any)
	if login["app_id"] != "cli_acme" || login["has_secret"] != true || !slices.Equal(login["tenant_keys"].([]any), []any{"tk_acme", "tk_partner"}) {
		t.Fatalf("login = %v", login)
	}
	if strings.Contains(page.Body, "acme-secret") {
		t.Fatal("the page shows the secret")
	}

	client.ActingAs(&admin).Put("/admin/login-security/feishu", url.Values{"region": {"feishu"}, "app_id": {"cli_acme"}}).
		AssertRedirect("/admin/login-security")
	if _, ok, _ := feishu.LoadLoginConfig(client.Context()); !ok {
		t.Fatal("an empty secret should keep the saved one")
	}
}

func TestTheWorkspaceFeishuAppSignsInItsOwnOrganization(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useFeishuApp(t, client.ActingAs(&admin), "/admin")
	api := fakeFeishu(client, "admin@example.com", "tk_acme")
	browser := client.NewBrowser()

	res, authorize := feishuLogin(t, browser, "")

	if authorize.Get("client_id") != "cli_acme" {
		t.Fatalf("authorized with %v, want the workspace's app", authorize)
	}
	res.AssertRedirect("/admin/dashboard")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		form, _ := url.ParseQuery(string(req.Body))
		return strings.Contains(req.URL, "/oauth/v3/token") && form.Get("client_secret") == "acme-secret"
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "feishu", "provider_id": "on_acme"})
}

func TestAMemberOfAnotherOrganizationIsShownItsKey(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useFeishuApp(t, client.ActingAs(&admin), "/admin")
	fakeFeishu(client, "admin@example.com", "tk_rival")
	browser := client.NewBrowser()

	res, _ := feishuLogin(t, browser, "")

	res.AssertRedirect("/login").
		AssertFlash("error", i18n.En("Your Feishu organization (:org) isn't trusted here. Ask an administrator to add it.", "org", "tk_rival"))
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "feishu"})
}

func TestWorkspacesSignInOnlyThroughTheirOwnFeishuApp(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	useFeishuApp(t, client.ActingAs(&admin), tests.PlatformURL+"/platform")
	tenant := tests.ProvisionAcme(t, client)
	tests.OnPlan(t, client, &tenant, "enterprise")
	providers := func(base string) []string {
		return client.NewBrowser().Get(base + "/login").AssertOK().Prop[[]string]("social_providers")
	}

	if got := providers(tests.PlatformURL); !slices.Contains(got, "feishu") {
		t.Fatalf("the platform offers %v, want feishu", got)
	}
	if got := providers(tests.AcmeURL); slices.Contains(got, "feishu") {
		t.Fatalf("acme offers the platform's Feishu app: %v", got)
	}
	client.NewBrowser().Get(tests.AcmeURL + "/auth/feishu/redirect").AssertNotFound()
	client.NewBrowser().Get(tests.AcmeURL + "/auth/feishu/callback?code=x&state=y").AssertNotFound()

	useFeishuApp(t, tests.AcmeOwner(t, client), tests.AcmeURL+"/admin")
	if got := providers(tests.AcmeURL); !slices.Contains(got, "feishu") {
		t.Fatalf("acme offers %v, want its own feishu", got)
	}
	fakeFeishu(client, "owner@acme.test", "tk_acme")
	res, authorize := feishuLogin(t, client.NewBrowser(), tests.AcmeURL)
	if authorize.Get("client_id") != "cli_acme" {
		t.Fatalf("authorized with %v", authorize)
	}
	res.AssertRedirect(tests.AcmeURL + "/admin/dashboard")
}

func TestOnlyPlansWithSingleSignOnOfferTheFeishuApp(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tenant := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	form := url.Values{"region": {"feishu"}, "app_id": {"cli_acme"}, "app_secret": {"s"}}

	if _, ok := tests.FindSection(owner.Get(tests.AcmeURL+"/admin/login-security").AssertOK(), "feishu"); ok {
		t.Fatal("a plan without single sign-on shows the Feishu app")
	}
	owner.Put(tests.AcmeURL+"/admin/login-security/feishu", form).AssertForbidden()

	tests.OnPlan(t, client, &tenant, "enterprise")
	owner.Put(tests.AcmeURL+"/admin/login-security/feishu", form).AssertRedirect(tests.AcmeURL + "/admin/login-security")
}

// A settings manager could otherwise trust an organization of their own and
// sign in as the owner.
func TestOnlySecurityManagersChangeTheFeishuApp(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "settings.view", "settings.manage")
	acting := client.ActingAs(&manager)

	acting.Put("/admin/login-security/feishu", url.Values{"region": {"feishu"}, "app_id": {"cli_x"}, "app_secret": {"s"}}).AssertForbidden()
	acting.Put("/admin/settings/feishu-bot", url.Values{"webhook": {""}}).AssertRedirect("/admin/settings")
}
