package dingtalk_test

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
	"app/modules/dingtalk"
	"app/tests"
)

// useDingTalkApp saves a DingTalk app that trusts ding_acme, through the
// login security page. base is "/admin" for a single-console install, AcmeURL+"/admin" for
// a workspace, or PlatformURL+"/platform" for the platform console.
func useDingTalkApp(t *testing.T, admin *laraveltest.Client, base string) {
	t.Helper()
	admin.Put(base+"/login-security/dingtalk", url.Values{
		"client_id": {"ding_acme"}, "client_secret": {"acme-secret"}, "corp_ids": {"ding_acme, ding_partner"},
	}).AssertRedirect(base + "/login-security")
}

// fakeDingTalk answers DingTalk's token and profile APIs for a member of the
// organization corpID.
func fakeDingTalk(client *laraveltest.Client, email, corpID string) *httpclienttest.Fake {
	return httpclienttest.New(client).
		Respond("api.dingtalk.com/v1.0/oauth2/userAccessToken", httpclienttest.JSON(map[string]any{"accessToken": "u-token", "corpId": corpID})).
		Respond("api.dingtalk.com/v1.0/contact/users/me", httpclienttest.JSON(map[string]any{
			"nick": "Zhang San", "unionId": "uid_acme", "openId": "oid_acme", "email": email,
		}))
}

// dingTalkLogin follows the redirect to DingTalk and back from it.
func dingTalkLogin(t *testing.T, browser *laraveltest.Client, base string) (*webtest.Response, url.Values) {
	t.Helper()
	authorize, err := url.Parse(browser.Get(base + "/auth/dingtalk/redirect").Header.Get("Location"))
	if err != nil || authorize.Host != "login.dingtalk.com" {
		t.Fatalf("redirected to %v", authorize)
	}
	query := authorize.Query()
	return browser.Get(base + "/auth/dingtalk/callback?authCode=the-code&state=" + url.QueryEscape(query.Get("state"))), query
}

func TestTheLoginPageOffersDingTalkOnceItsCredentialsAreSet(t *testing.T) {
	t.Parallel()
	without, _ := tests.Seeded(t, "admin@example.com")
	if got := without.Get("/login").AssertOK().Prop[[]string]("social_providers"); slices.Contains(got, "dingtalk") {
		t.Fatalf("offers %v without credentials", got)
	}

	with, admin := tests.Seeded(t, "admin@example.com")
	useDingTalkApp(t, with.ActingAs(&admin), "/admin")
	if got := with.Get("/login").AssertOK().Prop[[]string]("social_providers"); !slices.Contains(got, "dingtalk") {
		t.Fatalf("offers %v, want dingtalk", got)
	}
}

func TestWithoutCredentialsThereIsNoDingTalkLogin(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")

	client.NewBrowser().Get("/auth/dingtalk/redirect").AssertNotFound()
}

func TestTheSavedAppLinksTheAccountWithTheVerifiedEmail(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useDingTalkApp(t, client.ActingAs(&admin), "/admin")
	api := fakeDingTalk(client, "admin@example.com", "ding_acme")

	res, authorize := dingTalkLogin(t, client.NewBrowser(), "")

	if authorize.Get("client_id") != "ding_acme" || authorize.Get("scope") != "openid corpid" {
		t.Fatalf("authorized with %v, want the saved app", authorize)
	}
	res.AssertRedirect("/admin/dashboard").AssertCookieMissing("remember_web")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "/v1.0/oauth2/userAccessToken") && strings.Contains(string(req.Body), `"clientSecret":"acme-secret"`)
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "dingtalk", "provider_id": "uid_acme"})
}

func TestTheSavedAppRefusesAnEmailFromAnUntrustedOrganization(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useDingTalkApp(t, client.ActingAs(&admin), "/admin")
	fakeDingTalk(client, "admin@example.com", "ding_rival")
	browser := client.NewBrowser()

	res, _ := dingTalkLogin(t, browser, "")

	res.AssertRedirect("/login").
		AssertFlash("error", i18n.En("Your DingTalk organization (:org) isn't trusted here. Ask an administrator to add it.", "org", "ding_rival"))
	browser.Get("/admin/dashboard").AssertRedirect("/login")
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "dingtalk"})
}

func TestAdminSavesTheWorkspaceDingTalkAppWithAnEncryptedSecret(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	browser := client.ActingAs(&admin)

	browser.Put("/admin/login-security/dingtalk", url.Values{"client_id": {"ding_acme"}}).AssertInvalid("client_secret")
	useDingTalkApp(t, browser, "/admin")

	client.AssertDatabaseMissing("settings", db.Values{"key": dingtalk.KeyLoginSecret, "value": "acme-secret"})
	page := client.ActingAs(&admin).Get("/admin/login-security").AssertOK()
	section := tests.Section(t, page, "dingtalk")
	login := section["login"].(map[string]any)
	if login["client_id"] != "ding_acme" || login["has_secret"] != true || !slices.Equal(login["corp_ids"].([]any), []any{"ding_acme", "ding_partner"}) {
		t.Fatalf("login = %v", login)
	}
	if section["callback"] != "http://example.com/auth/dingtalk/callback" {
		t.Fatalf("callback = %v", section["callback"])
	}
	if strings.Contains(page.Body, "acme-secret") {
		t.Fatal("the page shows the secret")
	}

	client.ActingAs(&admin).Put("/admin/login-security/dingtalk", url.Values{"client_id": {"ding_acme"}}).
		AssertRedirect("/admin/login-security")
	if _, ok, _ := dingtalk.LoadLoginConfig(client.Context()); !ok {
		t.Fatal("an empty secret should keep the saved one")
	}

	client.ActingAs(&admin).Put("/admin/login-security/dingtalk", url.Values{}).AssertRedirect("/admin/login-security")
	if _, ok, _ := dingtalk.LoadLoginConfig(client.Context()); ok {
		t.Fatal("an empty client ID should turn the login off")
	}
}

func TestTheWorkspaceDingTalkAppSignsInItsOwnOrganization(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useDingTalkApp(t, client.ActingAs(&admin), "/admin")
	api := fakeDingTalk(client, "admin@example.com", "ding_acme")

	res, authorize := dingTalkLogin(t, client.NewBrowser(), "")

	if authorize.Get("client_id") != "ding_acme" {
		t.Fatalf("authorized with %v, want the workspace's app", authorize)
	}
	res.AssertRedirect("/admin/dashboard")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "/v1.0/oauth2/userAccessToken") && strings.Contains(string(req.Body), `"clientSecret":"acme-secret"`)
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "dingtalk", "provider_id": "uid_acme"})
}

func TestAMemberOfAnotherOrganizationIsShownItsID(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	useDingTalkApp(t, client.ActingAs(&admin), "/admin")
	fakeDingTalk(client, "admin@example.com", "ding_rival")

	res, _ := dingTalkLogin(t, client.NewBrowser(), "")

	res.AssertRedirect("/login").
		AssertFlash("error", i18n.En("Your DingTalk organization (:org) isn't trusted here. Ask an administrator to add it.", "org", "ding_rival"))
	client.AssertDatabaseMissing("users", db.Values{"id": admin.ID, "provider": "dingtalk"})
}

func TestWorkspacesSignInOnlyThroughTheirOwnDingTalkApp(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	useDingTalkApp(t, client.ActingAs(&admin), tests.PlatformURL+"/platform")
	tenant := tests.ProvisionAcme(t, client)
	tests.OnPlan(t, client, &tenant, "enterprise")
	providers := func(base string) []string {
		return client.NewBrowser().Get(base + "/login").AssertOK().Prop[[]string]("social_providers")
	}

	if got := providers(tests.PlatformURL); !slices.Contains(got, "dingtalk") {
		t.Fatalf("the platform offers %v, want dingtalk", got)
	}
	if got := providers(tests.AcmeURL); slices.Contains(got, "dingtalk") {
		t.Fatalf("acme offers the platform's DingTalk app: %v", got)
	}
	client.NewBrowser().Get(tests.AcmeURL + "/auth/dingtalk/redirect").AssertNotFound()
	client.NewBrowser().Get(tests.AcmeURL + "/auth/dingtalk/callback?authCode=x&state=y").AssertNotFound()
	if _, authorize := dingTalkLogin(t, client.NewBrowser(), tests.PlatformURL); authorize.Get("client_id") != "ding_acme" {
		t.Fatalf("the platform authorized with %v", authorize)
	}

	useDingTalkApp(t, tests.AcmeOwner(t, client), tests.AcmeURL+"/admin")
	if got := providers(tests.AcmeURL); !slices.Contains(got, "dingtalk") {
		t.Fatalf("acme offers %v, want its own dingtalk", got)
	}
	fakeDingTalk(client, "owner@acme.test", "ding_acme")
	res, authorize := dingTalkLogin(t, client.NewBrowser(), tests.AcmeURL)
	if authorize.Get("client_id") != "ding_acme" {
		t.Fatalf("authorized with %v", authorize)
	}
	res.AssertRedirect(tests.AcmeURL + "/admin/dashboard")
}

func TestOnlyPlansWithSingleSignOnOfferTheDingTalkApp(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tenant := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	form := url.Values{"client_id": {"ding_acme"}, "client_secret": {"s"}}

	if _, ok := tests.FindSection(owner.Get(tests.AcmeURL+"/admin/login-security").AssertOK(), "dingtalk"); ok {
		t.Fatal("a plan without single sign-on shows the DingTalk app")
	}
	owner.Put(tests.AcmeURL+"/admin/login-security/dingtalk", form).AssertForbidden()

	tests.OnPlan(t, client, &tenant, "enterprise")
	owner.Put(tests.AcmeURL+"/admin/login-security/dingtalk", form).AssertRedirect(tests.AcmeURL + "/admin/login-security")
}

// A settings manager could otherwise trust an organization of their own and
// sign in as the owner.
func TestOnlySecurityManagersChangeTheDingTalkApp(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "settings.view", "settings.manage")
	acting := client.ActingAs(&manager)

	acting.Put("/admin/login-security/dingtalk", url.Values{"client_id": {"ding_x"}, "client_secret": {"s"}}).AssertForbidden()
	acting.Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {""}}).AssertRedirect("/admin/settings")
}
