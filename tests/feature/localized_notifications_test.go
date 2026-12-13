package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"

	"app/actions"
	"app/internal/i18n"
	"app/modules/settings"
	"app/notifications"
	"app/tests"
)

func TestNotificationsReachEachUserInTheirLanguage(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	as := client.ActingAs(&admin)

	as.WithCookie("locale", "zh").Get("/dashboard").AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "locale": "zh"})

	err := actions.NotifyUser(client.Context(), admin.ID, notifications.Notice{
		Type: "welcome", Title: i18n.Key("notify.welcome_title"), Body: i18n.Key("notify.welcome_body"), Href: "/profile",
	})
	if err != nil {
		t.Fatal(err)
	}
	sent := queuedTitled(emails, "欢迎")
	if len(sent) != 1 || !strings.Contains(sent[0].Text, "查看详情：http://localhost/profile") {
		t.Fatalf("want one queued mail in the user's language linking to the console, got %+v", sent)
	}

	type list struct {
		Data []actions.NotificationItem `json:"data"`
	}
	zh := as.WithCookie("locale", "zh").GetJSON("/notifications").AssertOK().JSON[list]()
	if len(zh.Data) != 1 || zh.Data[0].Title != "欢迎" || zh.Data[0].Body != "你的账户已就绪。" {
		t.Fatalf("zh reader got %+v", zh.Data)
	}
	en := as.WithCookie("locale", "en").GetJSON("/notifications").AssertOK().JSON[list]()
	if len(en.Data) != 1 || en.Data[0].Title != "Welcome" {
		t.Fatalf("en reader got %+v", en.Data)
	}
}

func TestMailToSomeoneWhoNeverSignedInUsesTheWorkspaceLanguage(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	newcomer := tests.UserWith(t, client, "new@example.com")
	if err := settings.PutMany(client.Context(), map[string]string{settings.KeyDefaultLocale: "zh"}); err != nil {
		t.Fatal(err)
	}

	err := actions.NotifyUser(client.Context(), newcomer.ID, notifications.Notice{
		Type: "welcome", Title: i18n.Key("notify.welcome_title"), Body: i18n.Key("notify.welcome_body"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent := queuedTitled(emails, "欢迎"); len(sent) != 1 {
		t.Fatalf("want one mail in the workspace language, got %d", len(sent))
	}
}
