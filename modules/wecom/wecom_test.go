package wecom_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/internal/i18n"
	"app/models"
	"app/modules/settings"
	"app/modules/wecom"
	"app/tests"
)

const wecomHook = "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc-123"

func wecomAccepts(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).Respond("qyapi.weixin.qq.com/cgi-bin/webhook/*", httpclienttest.JSON(map[string]any{"errcode": 0, "errmsg": "ok"}))
}

func fakeWeCom(client *laraveltest.Client, email string) *httpclienttest.Fake {
	return httpclienttest.New(client).
		Respond("qyapi.weixin.qq.com/cgi-bin/gettoken*", httpclienttest.JSON(map[string]any{"errcode": 0, "access_token": "tok"})).
		Respond("qyapi.weixin.qq.com/cgi-bin/auth/getuserinfo*", httpclienttest.JSON(map[string]any{"errcode": 0, "userid": "zhangsan"})).
		Respond("qyapi.weixin.qq.com/cgi-bin/user/get*", httpclienttest.JSON(map[string]any{
			"errcode": 0, "userid": "zhangsan", "name": "Zhang San", "email": email,
		}))
}

func weComLogin(t *testing.T, browser *laraveltest.Client, base string) (*webtest.Response, url.Values) {
	t.Helper()
	authorize, err := url.Parse(browser.Get(base + "/auth/wecom/redirect").Header.Get("Location"))
	if err != nil || authorize.Host != "login.work.weixin.qq.com" {
		t.Fatalf("redirected to %v", authorize)
	}
	query := authorize.Query()

	return browser.Get(base + "/auth/wecom/callback?code=the-code&state=" + url.QueryEscape(query.Get("state"))), query
}

// saveApp saves a WeCom app through the login security page. base is "/admin" for a
// single-console install, AcmeURL+"/admin" for a workspace, or PlatformURL+"/platform"
// for the platform console.
func saveApp(t *testing.T, admin *laraveltest.Client, base string) {
	t.Helper()
	admin.Put(base+"/login-security/wecom", url.Values{
		"corp_id": {"ww_acme"}, "agent_id": {"1000002"}, "secret": {"acme-secret"},
	}).AssertRedirect(base + "/login-security")
}

func TestTheLoginPageOffersWeComOnceItsCredentialsAreSet(t *testing.T) {
	t.Parallel()
	without, _ := tests.Seeded(t, "admin@example.com")
	if got := without.Get("/login").AssertOK().Prop[[]string]("social_providers"); slices.Contains(got, "wecom") {
		t.Fatalf("offers %v without credentials", got)
	}

	with, admin := tests.Seeded(t, "admin@example.com")
	saveApp(t, with.ActingAs(&admin), "/admin")
	if got := with.Get("/login").AssertOK().Prop[[]string]("social_providers"); !slices.Contains(got, "wecom") {
		t.Fatalf("offers %v, want wecom", got)
	}
}

func TestWithoutCredentialsThereIsNoWeComLogin(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")

	client.NewBrowser().Get("/auth/wecom/redirect").AssertNotFound()
}

func TestTheSavedAppLinksTheAccountWithTheTrustedEmail(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveApp(t, client.ActingAs(&admin), "/admin")
	api := fakeWeCom(client, "admin@example.com")

	res, authorize := weComLogin(t, client.NewBrowser(), "")

	if authorize.Get("appid") != "ww_acme" || authorize.Get("agentid") != "1000002" {
		t.Fatalf("authorized with %v, want the saved app", authorize)
	}
	res.AssertRedirect("/admin/dashboard")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "/cgi-bin/gettoken") && strings.Contains(req.URL, "corpsecret=acme-secret")
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "wecom", "provider_id": "ww_acme:zhangsan"})
}

func TestAdminSavesTheWorkspaceWeComAppWithAnEncryptedSecret(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)

	acting.Put("/admin/login-security/wecom", url.Values{"corp_id": {"ww_acme"}, "agent_id": {"1000002"}}).AssertInvalid("secret")
	acting.Put("/admin/login-security/wecom", url.Values{"corp_id": {"ww_acme"}, "secret": {"x"}}).AssertInvalid("agent_id")
	saveApp(t, acting, "/admin")

	client.AssertDatabaseMissing("settings", db.Values{"key": wecom.KeyLoginSecret, "value": "acme-secret"})
	page := client.ActingAs(&admin).Get("/admin/login-security").AssertOK()
	section := tests.Section(t, page, "wecom")
	login := section["login"].(map[string]any)
	if login["corp_id"] != "ww_acme" || login["agent_id"] != "1000002" || login["has_secret"] != true {
		t.Fatalf("login = %v", login)
	}
	if section["callback"] != "http://example.com/auth/wecom/callback" {
		t.Fatalf("callback = %v", section["callback"])
	}
	if strings.Contains(page.Body, "acme-secret") {
		t.Fatal("the page shows the secret")
	}

	client.ActingAs(&admin).Put("/admin/login-security/wecom", url.Values{"corp_id": {"ww_acme"}, "agent_id": {"1000003"}}).
		AssertRedirect("/admin/login-security")
	cfg, ok, _ := wecom.LoadLoginConfig(client.Context())
	if !ok || cfg.Secret != "acme-secret" || cfg.AgentID != "1000003" {
		t.Fatalf("cfg = %+v, ok = %v", cfg, ok)
	}

	client.ActingAs(&admin).Put("/admin/login-security/wecom", url.Values{}).AssertRedirect("/admin/login-security")
	if _, ok, _ := wecom.LoadLoginConfig(client.Context()); ok {
		t.Fatal("an empty corp ID should turn the login off")
	}
}

func TestTheWorkspaceWeComAppSignsInItsOwnCorporation(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveApp(t, client.ActingAs(&admin), "/admin")
	api := fakeWeCom(client, "admin@example.com")

	res, authorize := weComLogin(t, client.NewBrowser(), "")

	if authorize.Get("appid") != "ww_acme" {
		t.Fatalf("authorized with %v, want the workspace's app", authorize)
	}
	res.AssertRedirect("/admin/dashboard")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "corpsecret=acme-secret")
	})
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "provider": "wecom", "provider_id": "ww_acme:zhangsan"})
}

func TestWorkspacesSignInOnlyThroughTheirOwnWeComApp(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	saveApp(t, client.ActingAs(&admin), tests.PlatformURL+"/platform")
	tenant := tests.ProvisionAcme(t, client)
	tests.OnPlan(t, client, &tenant, "enterprise")
	providers := func(base string) []string {
		return client.NewBrowser().Get(base + "/login").AssertOK().Prop[[]string]("social_providers")
	}

	if got := providers(tests.PlatformURL); !slices.Contains(got, "wecom") {
		t.Fatalf("the platform offers %v, want wecom", got)
	}
	if got := providers(tests.AcmeURL); slices.Contains(got, "wecom") {
		t.Fatalf("acme offers the platform's WeCom app: %v", got)
	}
	client.NewBrowser().Get(tests.AcmeURL + "/auth/wecom/redirect").AssertNotFound()

	saveApp(t, tests.AcmeOwner(t, client), tests.AcmeURL+"/admin")
	if got := providers(tests.AcmeURL); !slices.Contains(got, "wecom") {
		t.Fatalf("acme offers %v, want its own wecom", got)
	}
	fakeWeCom(client, "owner@acme.test")
	res, authorize := weComLogin(t, client.NewBrowser(), tests.AcmeURL)
	if authorize.Get("appid") != "ww_acme" {
		t.Fatalf("authorized with %v", authorize)
	}
	res.AssertRedirect(tests.AcmeURL + "/admin/dashboard")
}

func TestOnlyPlansWithSingleSignOnOfferTheWeComApp(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tenant := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	form := url.Values{"corp_id": {"ww_acme"}, "agent_id": {"1"}, "secret": {"s"}}

	if _, ok := tests.FindSection(owner.Get(tests.AcmeURL+"/admin/login-security").AssertOK(), "wecom"); ok {
		t.Fatal("a plan without single sign-on shows the WeCom app")
	}
	owner.Put(tests.AcmeURL+"/admin/login-security/wecom", form).AssertForbidden()

	tests.OnPlan(t, client, &tenant, "enterprise")
	owner.Put(tests.AcmeURL+"/admin/login-security/wecom", form).AssertRedirect(tests.AcmeURL + "/admin/login-security")
}

func TestOnlySecurityManagersChangeTheWeComApp(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "settings.view", "settings.manage")
	acting := client.ActingAs(&manager)

	acting.Put("/admin/login-security/wecom", url.Values{"corp_id": {"ww_x"}, "agent_id": {"1"}, "secret": {"s"}}).AssertForbidden()
	acting.Put("/admin/settings/wecom-bot", url.Values{"webhook": {""}}).AssertRedirect("/admin/settings")
}

func TestAdminSavesTheWeComGroup(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/wecom-bot", url.Values{"webhook": {wecomHook}}).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": wecom.KeyBotWebhook, "value": wecomHook})
	bot := tests.Section(t, client.ActingAs(&admin).Get("/admin/settings").AssertOK(), "wecom")["bot"].(map[string]any)
	if bot["webhook"] != wecomHook {
		t.Fatalf("bot = %v", bot)
	}
}

func TestTheWeComWebhookMustBeAWeComBot(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/wecom-bot", url.Values{
		"webhook": {"http://169.254.169.254/latest/meta-data"},
	}).AssertInvalid("webhook")
}

func TestEditorsCannotChangeTheWeComGroupOrSeeItsURL(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/wecom-bot", url.Values{"webhook": {wecomHook}}).AssertRedirect("/admin/settings")
	viewer := tests.UserWith(t, client, "viewer@example.com", "settings.view")
	acting := client.ActingAs(&viewer)
	acting.Put("/admin/settings/wecom-bot", url.Values{"webhook": {wecomHook}}).AssertForbidden()
	acting.Post("/admin/settings/wecom-bot/test", nil).AssertForbidden()
	if page := acting.Get("/admin/settings").AssertOK(); strings.Contains(page.Body, "abc-123") {
		t.Fatal("an editor sees the webhook URL")
	}
}

func TestTheTestButtonAndAlertsPostToTheGroups(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := wecomAccepts(client)
	acting := client.ActingAs(&admin)

	acting.Post("/admin/settings/wecom-bot/test", nil).AssertRedirect("/admin/settings")
	api.AssertNothingSent()

	const billingHook = "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=billing-1"
	acting.PutJSON("/admin/settings/wecom-bot", map[string]any{
		"webhook": wecomHook,
		"alerts":  []map[string]any{{"alert": models.NotifyPlanEnding, "webhook": billingHook}},
	}).AssertRedirect("/admin/settings")

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertSentCount(1)
	if sent := api.Sent()[0]; sent.URL != billingHook {
		t.Fatalf("posted to %s, want the billing group", sent.URL)
	}

	acting.Post("/admin/settings/wecom-bot/test", nil).AssertFlash("status", "Test message sent.")
	api.AssertSentCount(3)
}

func TestTheOperatorsAlertsCanGoToSeparateGroups(t *testing.T) {
	t.Parallel()
	const opsHook = "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=ops-1"
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/wecom-bot", url.Values{"webhook": {wecomHook}}).AssertRedirect("/admin/settings")
	if err := settings.Put(client.Context(), wecom.KeyBotWebhook+"."+models.NotifyOperationFailed, opsHook); err != nil {
		t.Fatal(err)
	}
	api := wecomAccepts(client)

	actions.NotifyOperatorsGroup(client.Context(), models.NotifyOperationFailed, i18n.Literal("Tenant operation failed"), i18n.Literal("backup on acme failed"))
	actions.NotifyOperatorsGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("acme ends soon"))

	sent := api.Sent()
	if len(sent) != 2 || sent[0].URL != opsHook || sent[1].URL != wecomHook {
		t.Fatalf("sent %v", sent)
	}
}
