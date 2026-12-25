package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"

	"app/actions"
	"app/internal/i18n"
	"app/mails"
	"app/modules/settings"
	"app/notifications"
	"app/tests"
)

func TestNotificationsReachEachUserInTheirLanguage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	as := client.ActingAs(&admin)

	as.WithCookie("locale", "zh").Get("/admin/dashboard").AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "locale": "zh"})

	err := actions.NotifyUser(client.Context(), admin.ID, notifications.Notice{
		Type: "welcome", Title: i18n.Key("Welcome"), Body: i18n.Key("Your account is ready."), Href: "/profile",
	})
	if err != nil {
		t.Fatal(err)
	}
	sent := queuedTitled(emails, "欢迎")
	if len(sent) != 1 || !strings.Contains(sent[0].HTML, `href="http://localhost/admin/profile"`) ||
		!strings.Contains(sent[0].Text, "查看详情") || !strings.Contains(sent[0].HTML, `href="http://localhost/admin/notifications/preferences"`) {
		t.Fatalf("want one queued mail in the user's language linking to the console, got %+v", sent)
	}

	type list struct {
		Data []actions.NotificationItem `json:"data"`
	}
	zh := as.WithCookie("locale", "zh").GetJSON("/admin/notifications").AssertOK().JSON[list]()
	if len(zh.Data) != 1 || zh.Data[0].Title != "欢迎" || zh.Data[0].Body != "你的账户已就绪。" {
		t.Fatalf("zh reader got %+v", zh.Data)
	}
	as.PutJSON("/admin/profile/preferences", map[string]any{"locale": "en"}).AssertNoContent()
	en := as.GetJSON("/admin/notifications").AssertOK().JSON[list]()
	if len(en.Data) != 1 || en.Data[0].Title != "Welcome" {
		t.Fatalf("en reader got %+v", en.Data)
	}
}

func TestMailToSomeoneWhoNeverSignedInUsesTheWorkspaceLanguage(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	newcomer := tests.UserWith(t, client, "new@example.com")
	if err := settings.PutMany(client.Context(), map[string]string{settings.KeyDefaultLocale: "zh"}); err != nil {
		t.Fatal(err)
	}

	err := actions.NotifyUser(client.Context(), newcomer.ID, notifications.Notice{
		Type: "welcome", Title: i18n.Key("Welcome"), Body: i18n.Key("Your account is ready."),
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent := queuedTitled(emails, "欢迎"); len(sent) != 1 {
		t.Fatalf("want one mail in the workspace language, got %d", len(sent))
	}
}

func TestAuthEmailIsWrittenInTheLanguageOfThePageThatAskedForIt(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)
	if err := settings.Put(client.Context(), settings.KeySiteName, "Acme Console"); err != nil {
		t.Fatal(err)
	}

	client.WithCookie("locale", "zh").Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	sent := emails.Queued[mails.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("reset emails = %d, want 1", len(sent))
	}
	email := sent[0].Email
	if email.Subject != "重置密码" || !strings.Contains(email.HTML, "Acme Console") ||
		!strings.Contains(email.HTML, `href="`+sent[0].Mailable.URL+`"`) || !strings.Contains(email.Text, "60 分钟后失效") {
		t.Fatalf("got subject %q\nhtml %s\ntext %s", email.Subject, email.HTML, email.Text)
	}
}

func TestPagesNameTheirLanguage(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	client.WithCookie("locale", "zh").Get("/login").AssertOK().AssertSee(`<html lang="zh" data-locale="zh"`)
	client.Get("/login").AssertOK().AssertSee(`<html lang="en" data-locale="en"`)
}
