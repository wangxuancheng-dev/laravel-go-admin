package telegram_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notificationtest"

	"app/actions"
	"app/events"
	"app/internal/i18n"
	"app/listeners"
	"app/models"
	"app/modules/settings"
	"app/modules/telegram"
	"app/notifications"
	"app/tests"
	telegramplugin "plugins/telegram"
)

const (
	botToken = "123456789:AAH-demo_token_abcdefghijklmnopqrstu"
	chatID   = "-1001234567890"
)

var chatForm = url.Values{"chat_id": {chatID}, "token": {botToken}}

func telegramAccepts(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).Respond("api.telegram.org/*", httpclienttest.JSON(map[string]any{"ok": true}))
}

func postedText(t *testing.T, req *httpclienttest.Request) string {
	t.Helper()
	body, err := req.JSON[map[string]any]()
	if err != nil {
		t.Fatal(err)
	}
	return body["text"].(string)
}

// defaultRoute is the workspace's default chat, or the zero route.
func defaultRoute(t *testing.T, client *laraveltest.Client) telegramplugin.Route {
	t.Helper()
	routes, err := telegram.LoadRoutes(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	route, _ := routes.Default.(telegramplugin.Route)
	return route
}

func TestAdminSavesTheTelegramChatWithAnEncryptedToken(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/telegram", chatForm).AssertRedirect("/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": telegram.KeyChatID, "value": chatID})
	client.AssertDatabaseMissing("settings", db.Values{"key": telegram.KeyBotToken, "value": botToken})
	if route := defaultRoute(t, client); route.Token != botToken || route.ChatID != chatID {
		t.Fatalf("route = %+v", route)
	}
	page := client.ActingAs(&admin).Get("/settings").AssertOK()
	chat := tests.Section(t, page, "telegram")["chat"].(map[string]any)
	if chat["chat_id"] != chatID || chat["has_token"] != true {
		t.Fatalf("chat = %v", chat)
	}
	if strings.Contains(page.Body, "AAH-demo") {
		t.Fatal("the settings page shows the token")
	}
}

func TestAnEmptyTokenKeepsTheSavedOneAndAnEmptyChatTurnsItOff(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)

	acting.Put("/settings/telegram", url.Values{"chat_id": {chatID}}).AssertInvalid("token")
	acting.Put("/settings/telegram", chatForm).AssertRedirect("/settings")

	acting.Put("/settings/telegram", url.Values{"chat_id": {"@acme_alerts"}}).AssertRedirect("/settings")
	if route := defaultRoute(t, client); route.Token != botToken || route.ChatID != "@acme_alerts" {
		t.Fatalf("route = %+v", route)
	}

	acting.Put("/settings/telegram", url.Values{"chat_id": {""}}).AssertRedirect("/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": telegram.KeyBotToken, "value": ""})
}

func TestTheFormRefusesAMalformedTokenOrChat(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/telegram", url.Values{
		"chat_id": {"https://t.me/acme"}, "token": {"123:abc/../../admin"},
	}).AssertInvalid("chat_id", "token")
}

func TestEditorCannotChangeTheTelegramChat(t *testing.T) {
	t.Parallel()
	client, editor := tests.Seeded(t, "demo@example.com")

	client.ActingAs(&editor).Put("/settings/telegram", chatForm).AssertForbidden()
	client.ActingAs(&editor).Post("/settings/telegram/test", nil).AssertForbidden()
}

func TestTheTestButtonPostsToTheSavedChat(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := telegramAccepts(client)
	acting := client.ActingAs(&admin)

	acting.Post("/settings/telegram/test", nil).AssertRedirect("/settings").AssertFlash("error", i18n.T(context.Background(), "telegram.chat_required"))
	acting.Put("/settings/telegram", chatForm).AssertRedirect("/settings")
	acting.Post("/settings/telegram/test", nil).AssertRedirect("/settings").AssertFlash("status", i18n.T(context.Background(), "integrations.test_message_sent"))

	sent := api.Sent()
	if len(sent) != 1 || sent[0].URL != "https://api.telegram.org/bot"+botToken+"/sendMessage" || !strings.HasPrefix(postedText(t, sent[0]), "<b>Test message</b>") {
		t.Fatalf("sent %v", sent)
	}
}

func TestARefusalIsShownWithoutTheToken(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	httpclienttest.New(client).Respond("api.telegram.org/*", httpclienttest.FailedConnection())
	acting := client.ActingAs(&admin)
	acting.Put("/settings/telegram", chatForm).AssertRedirect("/settings")

	res := acting.Post("/settings/telegram/test", nil).AssertRedirect("/settings")

	flash := res.Flash[string]("error")
	if !strings.HasPrefix(flash, i18n.T(context.Background(), "telegram.message_refused", "chat", chatID, "detail", "")) || strings.Contains(flash, "AAH-demo") {
		t.Fatalf("flash = %q", flash)
	}
}

func TestWorkspaceAlertsReachTheWorkspaceChat(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := telegramAccepts(client)

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	api.AssertNothingSent()

	client.ActingAs(&admin).Put("/settings/telegram", chatForm).AssertRedirect("/settings")
	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))

	api.AssertSentCount(1)
	if got := postedText(t, api.Sent()[0]); got != "<b>Plan ending soon</b>\nYour pro plan ends soon." {
		t.Fatalf("text = %q", got)
	}
}

func TestWorkspaceAlertsAreWrittenInTheWorkspaceLanguage(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/settings/telegram", chatForm).AssertRedirect("/settings")
	if err := settings.PutMany(client.Context(), map[string]string{settings.KeyDefaultLocale: "zh"}); err != nil {
		t.Fatal(err)
	}
	api := telegramAccepts(client)

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Key("notify.plan_ending_title"),
		i18n.Key("notify.plan_ending_tenant_plan", "plan", "pro", "date", "2026-12-20 00:00 UTC"))

	api.AssertSentCount(1)
	if got := postedText(t, api.Sent()[0]); got != "<b>套餐即将到期</b>\n你的 pro 套餐将于 2026-12-20 00:00 UTC 到期，请续费以保留相关功能。" {
		t.Fatalf("text = %q", got)
	}
}

func TestAFailedTenantOperationReachesTheOperatorsChat(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/settings/telegram", url.Values{
		"chat_id": {"-100999"}, "token": {botToken},
	}).AssertRedirect("/settings")
	api := telegramAccepts(client)

	err := listeners.NotifyOperatorsOfFailedOperation(client.Context(), events.TenantOperationFailed{
		Kind: "backup", TenantCode: "acme", Message: i18n.Literal("disk full"),
	})
	if err != nil {
		t.Fatal(err)
	}

	api.AssertSentCount(1)
	body, _ := api.Sent()[0].JSON[map[string]any]()
	if body["chat_id"] != "-100999" || !strings.HasPrefix(body["text"].(string), "<b>Tenant operation failed</b>") {
		t.Fatalf("body = %v", body)
	}
}

func TestAnAlertTypeCanPostToAChatOfItsOwn(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := telegramAccepts(client)
	acting := client.ActingAs(&admin)

	acting.PutJSON("/settings/telegram", map[string]any{
		"chat_id": chatID,
		"token":   botToken,
		"alerts":  []map[string]any{{"alert": models.NotifyPlanEnding, "chat_id": "-100777"}},
	}).AssertRedirect("/settings")

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	body, _ := api.Sent()[0].JSON[map[string]any]()
	if body["chat_id"] != "-100777" {
		t.Fatalf("posted to %v, want the alert's own chat", body["chat_id"])
	}

	acting.Post("/settings/telegram/test", nil).AssertFlash("status", i18n.T(context.Background(), "integrations.test_message_sent"))
	api.AssertSentCount(3)
}

func TestAnAlertChatAloneIsEnough(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	api := telegramAccepts(client)

	client.ActingAs(&admin).PutJSON("/settings/telegram", map[string]any{
		"token":  botToken,
		"alerts": []map[string]any{{"alert": models.NotifyPlanEnding, "chat_id": "-100777"}},
	}).AssertRedirect("/settings")

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))
	actions.NotifyWorkspaceGroup(client.Context(), "something.else", i18n.Literal("Other"), i18n.Literal("Not routed anywhere."))
	api.AssertSentCount(1)
}

func TestTheFormIgnoresAnUnknownAlertType(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).PutJSON("/settings/telegram", map[string]any{
		"chat_id": chatID, "token": botToken,
		"alerts": []map[string]any{{"alert": "nonsense", "chat_id": "-100777"}},
	}).AssertRedirect("/settings")
	client.AssertDatabaseMissing("settings", db.Values{"key": telegram.KeyChatID + ".nonsense"})
}

func TestTheOperatorsAlertsCanGoToSeparateChats(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/settings/telegram", url.Values{
		"chat_id": {chatID}, "token": {botToken},
	}).AssertRedirect("/settings")
	if err := settings.PutMany(client.Context(), map[string]string{
		telegram.KeyChatID: "",
		telegram.KeyChatID + "." + models.NotifyOperationFailed: "-100222",
	}); err != nil {
		t.Fatal(err)
	}
	api := telegramAccepts(client)

	actions.NotifyOperatorsGroup(client.Context(), models.NotifyOperationFailed, i18n.Literal("Tenant operation failed"), i18n.Literal("backup on acme failed"))
	actions.NotifyOperatorsGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("no default chat, so not sent"))

	api.AssertSentCount(1)
	if body, _ := api.Sent()[0].JSON[map[string]any](); body["chat_id"] != "-100222" {
		t.Fatalf("body = %v", body)
	}
}

// The queue posts group alerts, so a slow or unreachable chat service never
// holds up the request or task that raised one.
func TestGroupAlertsAreQueued(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/settings/telegram", chatForm).AssertRedirect("/settings")
	sent := notificationtest.New(client)

	actions.NotifyWorkspaceGroup(client.Context(), models.NotifyPlanEnding, i18n.Literal("Plan ending soon"), i18n.Literal("Your pro plan ends soon."))

	sent.AssertSent(func(s notificationtest.Sent[notifications.GroupNotice]) bool { return s.Queued })
}
