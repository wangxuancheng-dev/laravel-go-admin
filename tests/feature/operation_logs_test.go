package feature_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/models"
	"app/oplog"
)

func TestMutatingRequestsAreLogged(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Get("/admin/users").AssertOK()
	client.AssertDatabaseCount("operation_logs", 0)

	as.WithHeader("User-Agent", "oplog-test").
		Post("/admin/roles", url.Values{"name": {"Auditor"}, "slug": {"auditor"}}).
		AssertRedirect("/admin/roles")
	client.AssertDatabaseHas("operation_logs", db.Values{
		"user_id": admin.ID, "method": "POST", "path": "/admin/roles", "status": 302, "user_agent": "oplog-test",
	})

	logs, err := model.Query[models.OperationLog]().Where("path", "=", "/admin/roles").OrderByDesc("id").Limit(1).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Changes == nil {
		t.Fatalf("expected request input in changes, got %+v", logs)
	}
	var payload struct {
		Input map[string]any `json:"input"`
	}
	if err := json.Unmarshal([]byte(*logs[0].Changes), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Input["name"] != "Auditor" || payload.Input["slug"] != "auditor" {
		t.Fatalf("input = %#v", payload.Input)
	}
}

func TestLargeUploadsPassThroughTheOperationLog(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	pdf := []byte("%PDF-1.7 " + strings.Repeat("x", 3<<20))
	client.ActingAs(&admin).Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "large.pdf", Content: pdf}).
		AssertRedirect("/admin/media")
	client.AssertDatabaseHas("media_files", db.Values{"name": "large.pdf"})
}

func TestOperationLogsRedactSensitiveInput(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/admin/users", url.Values{
		"name": {"Secretive"}, "email": {"secretive@example.com"}, "password": {"Password123"},
	}).AssertRedirect("/admin/users")

	logs, err := model.Query[models.OperationLog]().Where("path", "=", "/admin/users").OrderByDesc("id").Limit(1).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Changes == nil {
		t.Fatalf("expected changes, got %+v", logs)
	}
	var payload struct {
		Input map[string]any `json:"input"`
	}
	if err := json.Unmarshal([]byte(*logs[0].Changes), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Input["password"] != oplog.Redacted {
		t.Fatalf("password not redacted: %#v", payload.Input)
	}
	if payload.Input["email"] != "secretive@example.com" {
		t.Fatalf("email = %#v", payload.Input["email"])
	}
	if strings.Contains(*logs[0].Changes, "Password123") {
		t.Fatalf("plaintext password leaked: %s", *logs[0].Changes)
	}
}

func TestOperationLogsHonorExtraRedactKeys(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/admin/login-security", url.Values{
		"min_password_length": {"8"}, "lockout_attempts": {"5"}, "lockout_minutes": {"1"}, "session_max_days": {"7"},
		"operation_days": {"90"}, "security_days": {"365"}, "oplog_redact_keys": {"slug"},
	}).AssertRedirect("/admin/login-security")

	as.Post("/admin/roles", url.Values{"name": {"Hidden"}, "slug": {"hidden-slug"}}).AssertRedirect("/admin/roles")

	logs, err := model.Query[models.OperationLog]().Where("path", "=", "/admin/roles").OrderByDesc("id").Limit(1).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Changes == nil {
		t.Fatalf("expected changes, got %+v", logs)
	}
	var payload struct {
		Input map[string]any `json:"input"`
	}
	if err := json.Unmarshal([]byte(*logs[0].Changes), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Input["slug"] != oplog.Redacted {
		t.Fatalf("slug should be redacted: %#v", payload.Input)
	}
	if payload.Input["name"] != "Hidden" {
		t.Fatalf("name = %#v", payload.Input["name"])
	}
}

func TestRefusedRequestsAreLoggedWithTheirStatus(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Delete("/admin/articles/1").AssertForbidden()
	client.AssertDatabaseHas("operation_logs", db.Values{
		"user_id": editor.ID, "method": "DELETE", "path": "/admin/articles/1", "status": 403,
	})
}

func TestGuestRequestsAreNotLogged(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")

	client.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong"}})
	client.AssertDatabaseCount("operation_logs", 0)
}

func TestLogoutIsLoggedWithTheUser(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/logout", nil).AssertRedirect("/login").AssertGuest()
	client.AssertDatabaseHas("operation_logs", db.Values{
		"user_id": admin.ID, "method": "POST", "path": "/logout", "status": 302,
	})
}

func TestTenantRequestsAreLoggedInTheTenantDatabase(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)

	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	acme.Post(acmeURL+"/admin/articles", url.Values{"title": {"Logged"}}).
		AssertRedirect(acmeURL + "/admin/articles")

	client.AssertDatabaseCount("operation_logs", 0)

	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	logs, err := model.Query[models.OperationLog]().Where("path", "=", "/admin/articles").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Status != 302 || logs[0].UserID == nil {
		t.Fatalf("tenant logs for /articles = %+v, want one by the owner with status 302", logs)
	}
}

func TestProductionCSPAllowsTheFontsAndCaptchaThePagesLoad(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", turnstileOn, laraveltest.Env(map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "false", "APP_URL": "http://example.com",
		"CACHE_STORE": "database", "SESSION_DRIVER": "database", "METRICS_TOKEN": "test-metrics",
	}))

	csp := client.Get("/login").AssertOK().Header.Get("Content-Security-Policy")
	for _, want := range []string{
		"style-src 'self' 'unsafe-inline' https://fonts.bunny.net",
		"font-src 'self' https://fonts.bunny.net",
		"script-src 'self' https://challenges.cloudflare.com",
		"frame-src 'self' https://challenges.cloudflare.com",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
}

func TestOperationLogsPageByCursorAndKeepTheirFilters(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	for range 25 {
		if err := model.Create(client.Context(), &models.OperationLog{Method: "POST", Path: "/admin/roles", Status: 302}); err != nil {
			t.Fatal(err)
		}
	}
	as := client.ActingAs(&admin)

	first := as.Get("/admin/operation-logs?method=POST").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("logs.data", 20)
			props.Missing("logs.total")
			props.Where[string]("logs.next_page_url", func(next string) bool {
				return strings.Contains(next, "method=POST") && strings.Contains(next, "cursor=")
			})
		})

	next := first.Prop[string]("logs.next_page_url")
	as.Get(next).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("logs.data", 5)
		props.Equals("logs.next_page_url", nil)
	})
}
