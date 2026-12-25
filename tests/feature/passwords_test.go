package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"

	"app/actions"
	"app/mails"
	"app/tests"
)

func TestUsersCanResetTheirPassword(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	sent := emails.Queued[mails.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("expected 1 reset email, got %d", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link.Path, "/reset-password/")

	client.Post("/reset-password", url.Values{
		"token":                 {token},
		"email":                 {user.Email},
		"password":              {"Password123"},
		"password_confirmation": {"Password123"},
	}).AssertRedirect("/login")

	client.Post("/login", url.Values{
		"email": {user.Email}, "password": {"Password123"},
	}).AssertRedirect("/admin/dashboard")
}

func TestAPICanResetPassword(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	client.PostJSON("/api/v1/forgot-password", map[string]string{"email": user.Email}).AssertOK()

	sent := emails.Queued[mails.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("expected 1 reset email, got %d", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link.Path, "/reset-password/")

	client.PostJSON("/api/v1/reset-password", map[string]string{
		"token":                 token,
		"email":                 user.Email,
		"password":              "Password123",
		"password_confirmation": "Password123",
	}).AssertOK()

	client.PostJSON("/api/v1/tokens", map[string]string{
		"email": user.Email, "password": "Password123",
	}).AssertOK()
}

// resetToken returns the token of the queued reset email sent to host.
func resetToken(t *testing.T, emails *mailtest.Fake, host string) string {
	t.Helper()
	for _, sent := range emails.Queued[mails.ResetPasswordEmail]() {
		link, err := url.Parse(sent.Mailable.URL)
		if err != nil {
			t.Fatal(err)
		}
		if link.Host == host {
			return strings.TrimPrefix(link.Path, "/reset-password/")
		}
	}
	t.Fatalf("no reset email for %s", host)
	return ""
}

func TestResetLinksOfTheSameUserIDInAnotherTenantDontCollide(t *testing.T) {
	t.Parallel()
	client := tests.New(t, tenancyOn, tenantStorage(t))
	emails := mailtest.New(client)
	client.Command("admin:create --name Ops --email ops@example.com --password OpsSecret1").AssertSuccessful()
	provisionAcme(t, client)

	// The tenant owner and the platform operator are both user 1 of their database.
	client.Post(acmeURL+"/forgot-password", url.Values{"email": {"owner@acme.test"}})
	client.Travel(2 * time.Minute)
	client.Post(platformURL+"/forgot-password", url.Values{"email": {"ops@example.com"}})

	client.Post(acmeURL+"/reset-password", url.Values{
		"token":                 {resetToken(t, emails, "acme.tenants.test")},
		"email":                 {"owner@acme.test"},
		"password":              {"NewSecret123"},
		"password_confirmation": {"NewSecret123"},
	}).AssertRedirect("/login")
	client.Post(platformURL+"/reset-password", url.Values{
		"token":                 {resetToken(t, emails, "platform.test")},
		"email":                 {"ops@example.com"},
		"password":              {"NewSecret123"},
		"password_confirmation": {"NewSecret123"},
	}).AssertRedirect("/login")

	client.NewBrowser().Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"NewSecret123"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	client.NewBrowser().Post(platformURL+"/login", url.Values{"email": {"ops@example.com"}, "password": {"NewSecret123"}}).
		AssertRedirect(platformURL + "/platform/dashboard")
}

func TestAResetTokenWorksOnceAndEndsRememberedLogins(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)
	if _, err := db.Table("users").Where("id", "=", user.ID).Update(client.Context(), db.Values{"remember_token": "stolen-cookie"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := actions.IssueTokenForUser(client.Context(), user.ID, "stolen", 0); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"user_id": user.ID})

	client.Post("/forgot-password", url.Values{"email": {user.Email}})
	form := url.Values{
		"token":                 {resetToken(t, emails, "example.com")},
		"email":                 {user.Email},
		"password":              {"Password123"},
		"password_confirmation": {"Password123"},
	}
	client.Post("/reset-password", form).AssertRedirect("/login")
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "remember_token": nil})
	client.AssertDatabaseMissing("personal_access_tokens", db.Values{"user_id": user.ID})

	form.Set("password", "Another123")
	form.Set("password_confirmation", "Another123")
	client.Post("/reset-password", form).AssertInvalid("email")
}
