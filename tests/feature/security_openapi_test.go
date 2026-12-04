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

func TestSecurityLogsDateRangeAndIPFilter(t *testing.T) {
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
	as.Get("/security-logs?from=2024-08-05T08:00&to=2024-08-05T10:00&event=login.success&ip=203.0.113&tz=UTC").
		AssertOK().
		AssertInertia("admin/security/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("from", "2024-08-05T08:00").Equals("to", "2024-08-05T10:00").Equals("ip", "203.0.113")
			props.Count("logs.data", 1)
		})

	csv := as.Get("/security-logs/export?from=2024-08-05T08:00&to=2024-08-05T10:00&ip=203.0.113&tz=UTC").AssertOK().Body
	if !strings.Contains(csv, "203.0.113.44") || strings.Contains(csv, "198.51.100.44") {
		t.Fatalf("unexpected CSV: %s", csv)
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

	me, _ := paths["/me"].(map[string]any)
	getMe, _ := me["get"].(map[string]any)
	if getMe == nil || getMe["responses"] == nil {
		t.Fatal("OpenAPI GET /me must declare responses")
	}
	tokens, _ := paths["/tokens"].(map[string]any)
	postTokens, _ := tokens["post"].(map[string]any)
	if postTokens == nil || postTokens["requestBody"] == nil {
		t.Fatal("OpenAPI POST /tokens should declare a requestBody")
	}
	components, _ := body["components"].(map[string]any)
	if components["securitySchemes"] == nil {
		t.Fatal("OpenAPI components.securitySchemes required")
	}
}

func TestAPIVersionIncludesApp(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	body := client.GetJSON("/api/version").AssertOK().JSON[map[string]string]()
	if body["laravel"] == "" {
		t.Fatal("missing laravel version")
	}
}
