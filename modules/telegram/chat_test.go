package telegram_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/events"
	"app/listeners"
	"app/modules/telegram"
	"app/tests"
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

func TestAdminSavesTheTelegramChatWithAnEncryptedToken(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/telegram", chatForm).AssertRedirect("/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": telegram.KeyChatID, "value": chatID})
	client.AssertDatabaseMissing("settings", db.Values{"key": telegram.KeyBotToken, "value": botToken})
	route, err := telegram.LoadRoute(client.Context())
	if err != nil || route.Token != botToken || route.ChatID != chatID {
		t.Fatalf("route = %+v, %v", route, err)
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
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)

	acting.Put("/settings/telegram", url.Values{"chat_id": {chatID}}).AssertInvalid("token")
	acting.Put("/settings/telegram", chatForm).AssertRedirect("/settings")

	acting.Put("/settings/telegram", url.Values{"chat_id": {"@acme_alerts"}}).AssertRedirect("/settings")
	if route, _ := telegram.LoadRoute(client.Context()); route.Token != botToken || route.ChatID != "@acme_alerts" {
		t.Fatalf("route = %+v", route)
	}

	acting.Put("/settings/telegram", url.Values{"chat_id": {""}}).AssertRedirect("/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": telegram.KeyBotToken, "value": ""})
}

func TestTheFormRefusesAMalformedTokenOrChat(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings/telegram", url.Values{
		"chat_id": {"https://t.me/acme"}, "token": {"123:abc/../../admin"},
	}).AssertInvalid("chat_id", "token")
}

func TestEditorCannotChangeTheTelegramChat(t *testing.T) {
	client, editor := tests.Seeded(t, "demo@example.com")

	client.ActingAs(&editor).Put("/settings/telegram", chatForm).AssertForbidden()
	client.ActingAs(&editor).Post("/settings/telegram/test", nil).AssertForbidden()
}

func TestTheTestButtonPostsToTheSavedChat(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")
	api := telegramAccepts(client)
	acting := client.ActingAs(&admin)

	acting.Post("/settings/telegram/test", nil).AssertRedirect("/settings").AssertFlash("error", "Save a Telegram chat first.")
	acting.Put("/settings/telegram", chatForm).AssertRedirect("/settings")
	acting.Post("/settings/telegram/test", nil).AssertRedirect("/settings").AssertFlash("status", "Test message sent.")

	sent := api.Sent()
	if len(sent) != 1 || sent[0].URL != "https://api.telegram.org/bot"+botToken+"/sendMessage" || !strings.HasPrefix(postedText(t, sent[0]), "<b>Test message</b>") {
		t.Fatalf("sent %v", sent)
	}
}

func TestARefusalIsShownWithoutTheToken(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")
	httpclienttest.New(client).Respond("api.telegram.org/*", httpclienttest.FailedConnection())
	acting := client.ActingAs(&admin)
	acting.Put("/settings/telegram", chatForm).AssertRedirect("/settings")

	res := acting.Post("/settings/telegram/test", nil).AssertRedirect("/settings")

	flash := res.Flash[string]("error")
	if !strings.HasPrefix(flash, "Telegram refused the message: ") || strings.Contains(flash, "AAH-demo") {
		t.Fatalf("flash = %q", flash)
	}
}

func TestWorkspaceAlertsReachTheWorkspaceChat(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")
	api := telegramAccepts(client)

	actions.NotifyWorkspaceGroup(client.Context(), "Plan ending soon", "Your pro plan ends soon.")
	api.AssertNothingSent()

	client.ActingAs(&admin).Put("/settings/telegram", chatForm).AssertRedirect("/settings")
	actions.NotifyWorkspaceGroup(client.Context(), "Plan ending soon", "Your pro plan ends soon.")

	api.AssertSentCount(1)
	if got := postedText(t, api.Sent()[0]); got != "<b>Plan ending soon</b>\nYour pro plan ends soon." {
		t.Fatalf("text = %q", got)
	}
}

func TestAFailedTenantOperationReachesTheOperatorsChat(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN": botToken, "TELEGRAM_CHAT_ID": "-100999",
	}))
	api := telegramAccepts(client)

	err := listeners.NotifyOperatorsOfFailedOperation(client.Context(), events.TenantOperationFailed{
		Kind: "backup", TenantCode: "acme", Message: "disk full",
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
