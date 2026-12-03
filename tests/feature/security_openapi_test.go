package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
)

func TestSecurityLogsAfterLogin(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	client.Post("/logout", nil)
	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"},
	}).AssertRedirect("/dashboard")

	client.AssertDatabaseHas("security_logs", db.Values{"event": "login.success"})
	client.ActingAs(&admin).Get("/security-logs").AssertOK().AssertInertia("admin/security/Index")
}

func TestOpenAPIDocument(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	body := client.GetJSON("/api/v1/openapi.json").AssertOK().JSON[map[string]any]()
	if body["openapi"] == nil {
		t.Fatalf("missing openapi field: %#v", body)
	}
	info, _ := body["info"].(map[string]any)
	if info["title"] == nil {
		t.Fatalf("missing info.title: %#v", body)
	}
}

func TestAPIVersionIncludesApp(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	body := client.GetJSON("/api/version").AssertOK().JSON[map[string]string]()
	if body["laravel"] == "" {
		t.Fatal("missing laravel version")
	}
}
