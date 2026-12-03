package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
)

// Expected /api/v1 path+method pairs from routes/api.go (keep in sync when adding routes).
var expectedAPIOperations = []string{
	"GET /openapi.json",
	"POST /tokens",
	"POST /forgot-password",
	"POST /reset-password",
	"GET /me",
	"GET /tokens",
	"DELETE /tokens/current",
	"DELETE /tokens/{token}",
	"GET /notifications",
	"POST /notifications/{notification}/read",
	"POST /notifications/read-all",
	"GET /users",
	"GET /users/{user}",
	"GET /roles",
	"GET /roles/{role}",
	"GET /clients",
	"POST /clients",
	"DELETE /clients/{client}",
	"GET /webhooks",
	"POST /webhooks",
	"DELETE /webhooks/{webhook}",
	"GET /operation-logs",
	"GET /operation-logs/export",
	"GET /security-logs",
	"GET /security-logs/export",
	"GET /usage",
	"GET /settings",
	"PUT /settings",
	"GET /dictionaries/{code}",
	"GET /articles",
	"GET /articles/{article}",
	"POST /articles",
	"PUT /articles/{article}",
	"DELETE /articles/{article}",
	"GET /tasks",
	"GET /tasks/{task}",
	"POST /tasks",
	"PUT /tasks/{task}",
	"DELETE /tasks/{task}",
	"GET /media",
	"POST /media",
	"DELETE /media/{mediaFile}",
}

func TestSecurityLogsAfterLogin(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	client.Post("/logout", nil)
	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"},
	}).AssertRedirect("/dashboard")

	client.AssertDatabaseHas("security_logs", db.Values{"event": "login.success"})
	as := client.ActingAs(&admin)
	as.Get("/security-logs").AssertOK().AssertInertia("admin/security/Index")
	as.Get("/security-logs?event=login.success").AssertOK().AssertInertia("admin/security/Index")

	csv := as.Get("/security-logs/export?event=login.success").AssertOK().Body
	if !strings.Contains(csv, "id,event,email,ip,user_agent,meta,created_at") {
		t.Fatalf("missing CSV header: %s", csv)
	}
	if !strings.Contains(csv, "login.success") {
		t.Fatalf("missing login.success row: %s", csv)
	}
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

	paths, _ := body["paths"].(map[string]any)
	missing := make([]string, 0)
	for _, op := range expectedAPIOperations {
		parts := strings.SplitN(op, " ", 2)
		method, path := strings.ToLower(parts[0]), parts[1]
		item, ok := paths[path].(map[string]any)
		if !ok {
			missing = append(missing, op+" (path)")
			continue
		}
		if item[method] == nil {
			missing = append(missing, op+" (method)")
		}
	}
	if len(missing) > 0 {
		t.Fatalf("OpenAPI missing operations:\n%s", strings.Join(missing, "\n"))
	}
}

func TestAPIVersionIncludesApp(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	body := client.GetJSON("/api/version").AssertOK().JSON[map[string]string]()
	if body["laravel"] == "" {
		t.Fatal("missing laravel version")
	}
}
