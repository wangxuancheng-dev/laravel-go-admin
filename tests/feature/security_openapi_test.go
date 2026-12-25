package feature_test

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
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

func TestOpenAPIDocument(t *testing.T) {
	t.Parallel()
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
	documented := map[string]bool{}
	for path, item := range paths {
		ops, _ := item.(map[string]any)
		for method := range ops {
			if method != "parameters" {
				documented[strings.ToUpper(method)+" "+path] = true
			}
		}
	}
	registered := apiOperations(t, client)
	var undocumented, stale []string
	for op := range registered {
		if !documented[op] {
			undocumented = append(undocumented, op)
		}
	}
	for op := range documented {
		if !registered[op] {
			stale = append(stale, op)
		}
	}
	slices.Sort(undocumented)
	slices.Sort(stale)
	if len(undocumented) > 0 {
		t.Errorf("routes missing from handlers/openapi/openapi.yaml:\n%s", strings.Join(undocumented, "\n"))
	}
	if len(stale) > 0 {
		t.Errorf("openapi.yaml documents operations with no route:\n%s", strings.Join(stale, "\n"))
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
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	body := client.GetJSON("/api/version").AssertOK().JSON[map[string]string]()
	if body["laravel"] == "" {
		t.Fatal("missing laravel version")
	}
}

// apiOperations lists every registered /api/v1 route as "METHOD /path",
// relative to the spec's /api/v1 server.
func apiOperations(t *testing.T, client *laraveltest.Client) map[string]bool {
	t.Helper()
	res := client.Command("route:list --json --path /api/v1/").AssertSuccessful()
	var routes []struct {
		Methods []string `json:"methods"`
		URI     string   `json:"uri"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &routes); err != nil {
		t.Fatalf("route:list --json: %v\n%s", err, res.Stdout)
	}
	ops := map[string]bool{}
	for _, route := range routes {
		path, ok := strings.CutPrefix(route.URI, "/api/v1")
		if !ok {
			continue
		}
		for _, method := range route.Methods {
			if method != "HEAD" {
				ops[method+" "+path] = true
			}
		}
	}
	if len(ops) == 0 {
		t.Fatal("route:list returned no /api/v1 routes")
	}
	return ops
}
