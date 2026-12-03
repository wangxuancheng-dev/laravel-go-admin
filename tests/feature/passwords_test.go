package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/mailtest"
)

func TestUsersCanResetTheirPassword(t *testing.T) {
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	sent := emails.Queued[auth.ResetPasswordEmail]()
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
	}).AssertRedirect("/dashboard")
}

func TestAPICanResetPassword(t *testing.T) {
	client, user := seeded(t, "demo@example.com")
	emails := mailtest.New(client)

	client.PostJSON("/api/v1/forgot-password", map[string]string{"email": user.Email}).AssertOK()

	sent := emails.Queued[auth.ResetPasswordEmail]()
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
