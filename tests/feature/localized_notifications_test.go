package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"

	"app/actions"
	"app/internal/i18n"
	"app/notifications"
)

func TestNotificationsReachEachUserInTheirLanguage(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	as := client.ActingAs(&admin)

	as.WithCookie("locale", "zh").Get("/dashboard").AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "locale": "zh"})

	err := actions.NotifyUser(client.Context(), admin.ID, notifications.Notice{Type: "welcome", Title: i18n.Key("notify.welcome_title"), Body: i18n.Key("notify.welcome_body")})
	if err != nil {
		t.Fatal(err)
	}
	if sent := emails.Emails(); len(sent) != 1 || sent[0].Subject != "欢迎" {
		t.Fatalf("want one mail in the user's language, got %+v", sent)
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
