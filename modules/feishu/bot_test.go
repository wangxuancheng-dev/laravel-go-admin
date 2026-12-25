package feishu_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	feishuplugin "plugins/feishu"

	"app/actions"
	"app/events"
	"app/internal/i18n"
	"app/listeners"
	"app/models"
	"app/modules/feishu"
	"app/modules/settings"
	"app/tests"
)

const feishuHook = "https://open.feishu.cn/open-apis/bot/v2/hook/abc-123"

func feishuAccepts(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).Respond("open.feishu.cn/*", httpclienttest.JSON(map[string]any{"code": 0, "msg": "success"}))
}

func postedTitle(t *testing.T, req *httpclienttest.Request) string {
	t.Helper()
	body, err := req.JSON[map[string]any]()
	if err != nil {
		t.Fatal(err)
	}
	return body["content"].(map[string]any)["post"].(map[string]any)["zh_cn"].(map[string]any)["title"].(string)
}

// defaultRoute is the workspace's default group, or the zero route.
func defaultRoute(t *testing.T, client *laraveltest.Client) feishuplugin.BotRoute {
	t.Helper()
	routes, err := feishu.LoadRoutes(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	route, _ := routes.Default.(feishuplugin.BotRoute)
	return route
}

func TestAdminSavesTheFeishuGroupWithAnEncryptedSecret(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/feishu-bot", url.Values{
		"webhook": {feishuHook},
		"secret":  {"demo-secret"},
	}).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": feishu.KeyBotWebhook, "value": feishuHook})
	client.AssertDatabaseMissing("settings", db.Values{"key": feishu.KeyBotSecret, "value": "demo-secret"})
	if route := defaultRoute(t, client); route.Secret != "demo-secret" {
		t.Fatalf("route = %+v", route)
	}
	page := client.ActingAs(&admin).Get("/admin/settings").AssertOK()
	bot := tests.Section(t, page, "feishu")["bot"].(map[string]any)
	if bot["webhook"] != feishuHook || bot["has_secret"] != true {
		t.Fatalf("bot = %v", bot)
	}
	if strings.Contains(page.Body, "demo-secret") || page.Prop[map[string]any]("settings")[feishu.KeyBotSecret] != nil {
		t.Fatal("the settings page shows the secret")
	}
}

func TestAnEmptySecretKeepsTheSavedOneUntilCleared(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)
	acting.Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}, "secret": {"demo-secret"}}).AssertRedirect("/admin/settings")

	acting.Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/admin/settings")
	if route := defaultRoute(t, client); route.Secret != "demo-secret" {
		t.Fatalf("secret = %q", route.Secret)
	}

	acting.Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}, "clear_secret": {"1"}}).AssertRedirect("/admin/settings")
	if route := defaultRoute(t, client); route.Secret != "" {
		t.Fatalf("secret = %q", route.Secret)
	}
}

func TestTheFeishuWebhookMustBeAFeishuBot(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/feishu-bot", url.Values{
		"webhook": {"http://169.254.169.254/latest/meta-data"},
	}).AssertInvalid("webhook")
}

func TestEditorCannotChangeTheFeishuGroup(t *testing.T) {
	t.Parallel()
	client, editor := tests.Seeded(t, "demo@example.com")

	client.ActingAs(&editor).Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertForbidden()
	client.ActingAs(&editor).Post("/admin/settings/feishu-bot/test", nil).AssertForbidden()
}

func TestTheTestButtonPostsToTheSavedGroup(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := feishuAccepts(client)
	acting := client.ActingAs(&admin)
	acting.Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}, "secret": {"demo-secret"}}).AssertRedirect("/admin/settings")

	acting.Post("/admin/settings/feishu-bot/test", nil).AssertRedirect("/admin/settings").AssertFlash("status", "Test message sent.")

	sent := api.Sent()
	if len(sent) != 1 || sent[0].URL != feishuHook || postedTitle(t, sent[0]) != "Test message" {
		t.Fatalf("sent %v", sent)
	}
	if body, _ := sent[0].JSON[map[string]any](); body["sign"] == nil {
		t.Fatalf("unsigned: %v", body)
	}
}

func TestWorkspaceAlertsReachTheWorkspaceGroup(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := feishuAccepts(client)

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertNothingSent()

	client.ActingAs(&admin).Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/admin/settings")
	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))

	api.AssertSentCount(1)
	if got := postedTitle(t, api.Sent()[0]); got != "Plan ending soon" {
		t.Fatalf("title = %q", got)
	}
}

func TestAFailedTenantOperationReachesTheOperatorsGroup(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/admin/settings")
	api := feishuAccepts(client)

	err := listeners.NotifyOperatorsOfFailedOperation(client.Context(), events.TenantOperationFailed{
		Kind: "backup", TenantCode: "acme", Message: i18n.Literal("disk full"),
	})
	if err != nil {
		t.Fatal(err)
	}

	api.AssertSentCount(1)
	if got := postedTitle(t, api.Sent()[0]); got != "Tenant operation failed" {
		t.Fatalf("title = %q", got)
	}
}

func TestEditorsDontSeeTheWebhookURL(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/admin/settings")
	editor, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	page := client.ActingAs(&editor).Get("/admin/settings").AssertOK()
	if strings.Contains(page.Body, "abc-123") {
		t.Fatal("an editor sees the webhook URL")
	}
}

func TestAnAlertTypeCanPostToAGroupOfItsOwn(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := feishuAccepts(client)
	const billingHook = "https://open.feishu.cn/open-apis/bot/v2/hook/billing-1"

	client.ActingAs(&admin).PutJSON("/admin/settings/feishu-bot", map[string]any{
		"webhook": feishuHook,
		"alerts":  []map[string]any{{"alert": models.NotifyPlanEnding, "webhook": billingHook, "secret": "billing-secret"}},
	}).AssertRedirect("/admin/settings")
	client.AssertDatabaseMissing("settings", db.Values{"key": feishu.KeyBotSecret + "." + models.NotifyPlanEnding, "value": "billing-secret"})

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertSentCount(1)
	if sent := api.Sent()[0]; sent.URL != billingHook {
		t.Fatalf("posted to %s, want the billing group", sent.URL)
	}
	if body, _ := api.Sent()[0].JSON[map[string]any](); body["sign"] == nil {
		t.Fatalf("unsigned: %v", body)
	}

	client.ActingAs(&admin).Post("/admin/settings/feishu-bot/test", nil).AssertFlash("status", "Test message sent.")
	api.AssertSentCount(3)
}

func TestTheOperatorsAlertsCanGoToSeparateGroups(t *testing.T) {
	t.Parallel()
	const opsHook = "https://open.feishu.cn/open-apis/bot/v2/hook/ops-1"
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/admin/settings")
	if err := settings.Put(client.Context(), feishu.KeyBotWebhook+"."+models.NotifyOperationFailed, opsHook); err != nil {
		t.Fatal(err)
	}
	api := feishuAccepts(client)

	actions.NotifyOperatorsGroup(client.Context(), models.NotifyOperationFailed, i18n.Literal("Tenant operation failed"), i18n.Literal("backup on acme failed"))
	actions.NotifyOperatorsGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("acme ends soon"))

	sent := api.Sent()
	if len(sent) != 2 || sent[0].URL != opsHook || sent[1].URL != feishuHook {
		t.Fatalf("sent %v", sent)
	}
}
