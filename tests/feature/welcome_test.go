package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"app/tests"
)

func TestTheHomePageRedirectsGuestsToLogin(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	client.Get("/").AssertRedirect("/login")
}

func TestEachConsolesPrefixOpensItsDashboard(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.NewBrowser().Get("/admin").AssertRedirect("/login")
	client.ActingAs(&admin).Get("/admin").AssertRedirect("/admin/dashboard")
	client.ActingAs(&admin).Get("/articles").AssertNotFound()
}

func TestVisitorsPagesAreOutsideTheConsoles(t *testing.T) {
	t.Parallel()
	res := tests.New(t).Command("route:list --json").AssertSuccessful()
	var routes []struct {
		Name string `json:"name"`
		URI  string `json:"uri"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &routes); err != nil {
		t.Fatalf("route:list --json: %v\n%s", err, res.Stdout)
	}
	public := 0
	for _, route := range routes {
		if !strings.HasPrefix(route.Name, "public.") {
			continue
		}
		public++
		if first, _, _ := strings.Cut(strings.TrimPrefix(route.URI, "/"), "/"); first == "admin" || first == "platform" {
			t.Errorf("%s is a visitors' page inside a console: %s", route.Name, route.URI)
		}
	}
	if public == 0 {
		t.Fatal("route:list named no visitors' pages")
	}
}
