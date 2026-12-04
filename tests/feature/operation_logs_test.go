package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/models"
)

func TestMutatingRequestsAreLogged(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Get("/users").AssertOK()
	client.AssertDatabaseCount("operation_logs", 0)

	as.WithHeader("User-Agent", "oplog-test").
		Post("/roles", url.Values{"name": {"Auditor"}, "slug": {"auditor"}}).
		AssertRedirect("/roles")
	client.AssertDatabaseHas("operation_logs", db.Values{
		"user_id": admin.ID, "method": "POST", "path": "/roles", "status": 302, "user_agent": "oplog-test",
	})
}

func TestRefusedRequestsAreLoggedWithTheirStatus(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Delete("/articles/1").AssertForbidden()
	client.AssertDatabaseHas("operation_logs", db.Values{
		"user_id": editor.ID, "method": "DELETE", "path": "/articles/1", "status": 403,
	})
}

func TestGuestRequestsAreNotLogged(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")

	client.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong"}})
	client.AssertDatabaseCount("operation_logs", 0)
}

func TestTenantRequestsAreLoggedInTheTenantDatabase(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)

	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")
	acme.Post(acmeURL+"/articles", url.Values{"title": {"Logged"}, "slug": {"logged"}}).
		AssertRedirect(acmeURL + "/articles")

	client.AssertDatabaseCount("operation_logs", 0)

	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	logs, err := model.Query[models.OperationLog]().Where("path", "=", "/articles").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Status != 302 || logs[0].UserID == nil {
		t.Fatalf("tenant logs for /articles = %+v, want one by the owner with status 302", logs)
	}
}

func TestProductionCSPAllowsTheFontsAndCaptchaThePagesLoad(t *testing.T) {
	t.Setenv("CAPTCHA_DRIVER", "turnstile")
	t.Setenv("CAPTCHA_SITE_KEY", "site")
	t.Setenv("CAPTCHA_SECRET_KEY", "secret")
	client, _ := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com"}))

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
	client, admin := seeded(t, "admin@example.com")
	for range 25 {
		if err := model.Create(client.Context(), &models.OperationLog{Method: "POST", Path: "/roles", Status: 302}); err != nil {
			t.Fatal(err)
		}
	}
	as := client.ActingAs(&admin)

	first := as.Get("/operation-logs?method=POST").AssertOK().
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
