package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
)

func TestSecurityLogsAfterLogin(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.Post("/logout", nil)
	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"},
	}).AssertRedirect("/admin/dashboard")

	client.AssertDatabaseHas("security_logs", db.Values{"event": "login.success"})
	as := client.ActingAs(&admin)
	as.Get("/admin/security-logs").AssertOK().AssertInertia("admin/security/Index")
	as.Get("/admin/security-logs?event=login.success").AssertOK().AssertInertia("admin/security/Index")

	csv := as.Get("/admin/security-logs/export?event=login.success").AssertOK().Body
	if !strings.Contains(csv, "id,event,email,ip,user_agent,meta,created_at") {
		t.Fatalf("missing CSV header: %s", csv)
	}
	if !strings.Contains(csv, "login.success") {
		t.Fatalf("missing login.success row: %s", csv)
	}
}

func TestSecurityLogsDateRangeAndIPFilter(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	ipKeep := "203.0.113.44"
	ipDrop := "198.51.100.44"
	email := "admin@example.com"

	keep := models.SecurityLog{Event: "login.success", Email: &email, IP: &ipKeep}
	outside := models.SecurityLog{Event: "login.success", Email: &email, IP: &ipKeep}
	wrongIP := models.SecurityLog{Event: "login.success", Email: &email, IP: &ipDrop}
	for _, row := range []*models.SecurityLog{&keep, &outside, &wrongIP} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	inRange := time.Date(2024, 8, 5, 9, 0, 0, 0, time.UTC)
	outRange := time.Date(2024, 8, 1, 9, 0, 0, 0, time.UTC)
	for id, at := range map[int64]time.Time{keep.ID: inRange, outside.ID: outRange, wrongIP.ID: inRange} {
		if _, err := db.Exec(ctx, "UPDATE security_logs SET created_at = ? WHERE id = ?", at, id); err != nil {
			t.Fatal(err)
		}
	}

	as := client.ActingAs(&admin)
	as.Get("/admin/security-logs?from=2024-08-05T08:00&to=2024-08-05T10:00&event=login.success&ip=203.0.113&tz=UTC").
		AssertOK().
		AssertInertia("admin/security/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("from", "2024-08-05T08:00").Equals("to", "2024-08-05T10:00").Equals("ip", "203.0.113")
			props.Count("logs.data", 1)
		})

	csv := as.Get("/admin/security-logs/export?from=2024-08-05T08:00&to=2024-08-05T10:00&ip=203.0.113&tz=UTC").AssertOK().Body
	if !strings.Contains(csv, "203.0.113.44") || strings.Contains(csv, "198.51.100.44") {
		t.Fatalf("unexpected CSV: %s", csv)
	}
}

func TestAPIVersionIncludesApp(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	body := client.GetJSON("/api/version").AssertOK().JSON[map[string]string]()
	if body["laravel"] == "" {
		t.Fatal("missing laravel version")
	}
}
