package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/events"
	"app/listeners"
	"app/models"
	"app/modules/settings"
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

func TestAdminSavesTheFeishuGroupWithAnEncryptedSecret(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/feishu-bot", url.Values{
		"webhook": {feishuHook},
		"secret":  {"demo-secret"},
	}).AssertRedirect("/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": settings.KeyFeishuBotWebhook, "value": feishuHook})
	client.AssertDatabaseMissing("settings", db.Values{"key": settings.KeyFeishuBotSecret, "value": "demo-secret"})
	route, err := settings.LoadFeishuBotRoute(client.Context())
	if err != nil || route.Secret != "demo-secret" {
		t.Fatalf("route = %+v, %v", route, err)
	}
	page := client.ActingAs(&admin).Get("/settings").AssertOK().
		AssertProp("feishu_bot.webhook", feishuHook).
		AssertProp("feishu_bot.has_secret", true)
	if strings.Contains(page.Body, "demo-secret") || page.Prop[map[string]any]("settings")[settings.KeyFeishuBotSecret] != nil {
		t.Fatal("the settings page shows the secret")
	}
}

func TestAnEmptySecretKeepsTheSavedOneUntilCleared(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)
	acting.Put("/settings/feishu-bot", url.Values{"webhook": {feishuHook}, "secret": {"demo-secret"}}).AssertRedirect("/settings")

	acting.Put("/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/settings")
	if route, _ := settings.LoadFeishuBotRoute(client.Context()); route.Secret != "demo-secret" {
		t.Fatalf("secret = %q", route.Secret)
	}

	acting.Put("/settings/feishu-bot", url.Values{"webhook": {feishuHook}, "clear_secret": {"1"}}).AssertRedirect("/settings")
	if route, _ := settings.LoadFeishuBotRoute(client.Context()); route.Secret != "" {
		t.Fatalf("secret = %q", route.Secret)
	}
}

func TestTheFeishuWebhookMustBeAFeishuBot(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/feishu-bot", url.Values{
		"webhook": {"http://169.254.169.254/latest/meta-data"},
	}).AssertInvalid("webhook")
}

func TestEditorCannotChangeTheFeishuGroup(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Put("/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertForbidden()
	client.ActingAs(&editor).Post("/settings/feishu-bot/test", nil).AssertForbidden()
}

func TestTheTestButtonPostsToTheSavedGroup(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	feishu := feishuAccepts(client)
	acting := client.ActingAs(&admin)
	acting.Put("/settings/feishu-bot", url.Values{"webhook": {feishuHook}, "secret": {"demo-secret"}}).AssertRedirect("/settings")

	acting.Post("/settings/feishu-bot/test", nil).AssertRedirect("/settings").AssertFlash("status", "Test message sent.")

	sent := feishu.Sent()
	if len(sent) != 1 || sent[0].URL != feishuHook || postedTitle(t, sent[0]) != "Test message" {
		t.Fatalf("sent %v", sent)
	}
	if body, _ := sent[0].JSON[map[string]any](); body["sign"] == nil {
		t.Fatalf("unsigned: %v", body)
	}
}

func TestWorkspaceAlertsReachTheWorkspaceGroup(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	feishu := feishuAccepts(client)

	actions.NotifyWorkspaceGroup(client.Context(), "Plan ending soon", "Your pro plan ends soon.")
	feishu.AssertNothingSent()

	client.ActingAs(&admin).Put("/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/settings")
	actions.NotifyWorkspaceGroup(client.Context(), "Plan ending soon", "Your pro plan ends soon.")

	feishu.AssertSentCount(1)
	if got := postedTitle(t, feishu.Sent()[0]); got != "Plan ending soon" {
		t.Fatalf("title = %q", got)
	}
}

func TestAFailedTenantOperationReachesTheOperatorsGroup(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"FEISHU_BOT_WEBHOOK": feishuHook}))
	feishu := feishuAccepts(client)

	err := listeners.NotifyOperatorsOfFailedOperation(client.Context(), events.TenantOperationFailed{
		Kind: "backup", TenantCode: "acme", Message: "disk full",
	})
	if err != nil {
		t.Fatal(err)
	}

	feishu.AssertSentCount(1)
	if got := postedTitle(t, feishu.Sent()[0]); got != "Tenant operation failed" {
		t.Fatalf("title = %q", got)
	}
}

func TestEditorsDontSeeTheWebhookURL(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/settings/feishu-bot", url.Values{"webhook": {feishuHook}}).AssertRedirect("/settings")
	editor, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	page := client.ActingAs(&editor).Get("/settings").AssertOK()
	if strings.Contains(page.Body, "abc-123") {
		t.Fatal("an editor sees the webhook URL")
	}
}
