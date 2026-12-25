package dingtalk_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	dingtalkplugin "plugins/dingtalk"

	"app/actions"
	"app/events"
	"app/internal/i18n"
	"app/listeners"
	"app/models"
	"app/modules/dingtalk"
	"app/modules/settings"
	"app/tests"
)

const dingtalkHook = "https://oapi.dingtalk.com/robot/send?access_token=abc-123"

func dingtalkAccepts(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).Respond("oapi.dingtalk.com/*", httpclienttest.JSON(map[string]any{"errcode": 0, "errmsg": "ok"}))
}

// token is the access_token of the webhook a message was posted to.
func token(req *httpclienttest.Request) string {
	target, _ := url.Parse(req.URL)
	return target.Query().Get("access_token")
}

// signed reports whether the post carries DingTalk's timestamp and sign.
func signed(req *httpclienttest.Request) bool {
	target, _ := url.Parse(req.URL)
	query := target.Query()
	return query.Get("timestamp") != "" && query.Get("sign") != ""
}

func postedTitle(t *testing.T, req *httpclienttest.Request) string {
	t.Helper()
	body, err := req.JSON[map[string]any]()
	if err != nil {
		t.Fatal(err)
	}
	return body["markdown"].(map[string]any)["title"].(string)
}

// defaultRoute is the workspace's default group, or the zero route.
func defaultRoute(t *testing.T, client *laraveltest.Client) dingtalkplugin.BotRoute {
	t.Helper()
	routes, err := dingtalk.LoadRoutes(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	route, _ := routes.Default.(dingtalkplugin.BotRoute)
	return route
}

func TestAdminSavesTheDingTalkGroupWithAnEncryptedSecret(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/dingtalk-bot", url.Values{
		"webhook": {dingtalkHook},
		"secret":  {"demo-secret"},
	}).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": dingtalk.KeyBotWebhook, "value": dingtalkHook})
	client.AssertDatabaseMissing("settings", db.Values{"key": dingtalk.KeyBotSecret, "value": "demo-secret"})
	if route := defaultRoute(t, client); route.Secret != "demo-secret" {
		t.Fatalf("route = %+v", route)
	}
	page := client.ActingAs(&admin).Get("/admin/settings").AssertOK()
	bot := tests.Section(t, page, "dingtalk")["bot"].(map[string]any)
	if bot["webhook"] != dingtalkHook || bot["has_secret"] != true {
		t.Fatalf("bot = %v", bot)
	}
	if strings.Contains(page.Body, "demo-secret") || page.Prop[map[string]any]("settings")[dingtalk.KeyBotSecret] != nil {
		t.Fatal("the settings page shows the secret")
	}
}

func TestAnEmptySecretKeepsTheSavedOneUntilCleared(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)
	acting.Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}, "secret": {"demo-secret"}}).AssertRedirect("/admin/settings")

	acting.Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}}).AssertRedirect("/admin/settings")
	if route := defaultRoute(t, client); route.Secret != "demo-secret" {
		t.Fatalf("secret = %q", route.Secret)
	}

	acting.Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}, "clear_secret": {"1"}}).AssertRedirect("/admin/settings")
	if route := defaultRoute(t, client); route.Secret != "" {
		t.Fatalf("secret = %q", route.Secret)
	}
}

func TestTheDingTalkWebhookMustBeADingTalkBot(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings/dingtalk-bot", url.Values{
		"webhook": {"http://169.254.169.254/latest/meta-data"},
	}).AssertInvalid("webhook")
}

func TestEditorCannotChangeTheDingTalkGroup(t *testing.T) {
	t.Parallel()
	client, editor := tests.Seeded(t, "demo@example.com")

	client.ActingAs(&editor).Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}}).AssertForbidden()
	client.ActingAs(&editor).Post("/admin/settings/dingtalk-bot/test", nil).AssertForbidden()
}

func TestTheTestButtonPostsToTheSavedGroup(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := dingtalkAccepts(client)
	acting := client.ActingAs(&admin)
	acting.Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}, "secret": {"demo-secret"}}).AssertRedirect("/admin/settings")

	acting.Post("/admin/settings/dingtalk-bot/test", nil).AssertRedirect("/admin/settings").AssertFlash("status", "Test message sent.")

	sent := api.Sent()
	if len(sent) != 1 || token(sent[0]) != "abc-123" || postedTitle(t, sent[0]) != "Test message" {
		t.Fatalf("sent %v", sent)
	}
	if !signed(sent[0]) {
		t.Fatalf("unsigned: %s", sent[0].URL)
	}
}

func TestWorkspaceAlertsReachTheWorkspaceGroup(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := dingtalkAccepts(client)

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertNothingSent()

	client.ActingAs(&admin).Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}}).AssertRedirect("/admin/settings")
	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))

	api.AssertSentCount(1)
	if got := postedTitle(t, api.Sent()[0]); got != "Plan ending soon" {
		t.Fatalf("title = %q", got)
	}
}

func TestAFailedTenantOperationReachesTheOperatorsGroup(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}}).AssertRedirect("/admin/settings")
	api := dingtalkAccepts(client)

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
	client.ActingAs(&admin).Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}}).AssertRedirect("/admin/settings")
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
	api := dingtalkAccepts(client)
	const billingHook = "https://oapi.dingtalk.com/robot/send?access_token=billing-1"

	client.ActingAs(&admin).PutJSON("/admin/settings/dingtalk-bot", map[string]any{
		"webhook": dingtalkHook,
		"alerts":  []map[string]any{{"alert": models.NotifyPlanEnding, "webhook": billingHook, "secret": "billing-secret"}},
	}).AssertRedirect("/admin/settings")
	client.AssertDatabaseMissing("settings", db.Values{"key": dingtalk.KeyBotSecret + "." + models.NotifyPlanEnding, "value": "billing-secret"})

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertSentCount(1)
	if sent := api.Sent()[0]; token(sent) != "billing-1" {
		t.Fatalf("posted to %s, want the billing group", sent.URL)
	}
	if !signed(api.Sent()[0]) {
		t.Fatalf("unsigned: %s", api.Sent()[0].URL)
	}

	client.ActingAs(&admin).Post("/admin/settings/dingtalk-bot/test", nil).AssertFlash("status", "Test message sent.")
	api.AssertSentCount(3)
}

func TestTheOperatorsAlertsCanGoToSeparateGroups(t *testing.T) {
	t.Parallel()
	const opsHook = "https://oapi.dingtalk.com/robot/send?access_token=ops-1"
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/dingtalk-bot", url.Values{"webhook": {dingtalkHook}}).AssertRedirect("/admin/settings")
	if err := settings.Put(client.Context(), dingtalk.KeyBotWebhook+"."+models.NotifyOperationFailed, opsHook); err != nil {
		t.Fatal(err)
	}
	api := dingtalkAccepts(client)

	actions.NotifyOperatorsGroup(client.Context(), models.NotifyOperationFailed, i18n.Literal("Tenant operation failed"), i18n.Literal("backup on acme failed"))
	actions.NotifyOperatorsGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("acme ends soon"))

	sent := api.Sent()
	if len(sent) != 2 || token(sent[0]) != "ops-1" || token(sent[1]) != "abc-123" {
		t.Fatalf("sent %v", sent)
	}
}
