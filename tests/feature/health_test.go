package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/internal/health"
	"app/tests"
)

func TestHealthzIsAnAliasForLiveness(t *testing.T) {
	client := tests.New(t)

	body := client.Get("/healthz").AssertOK().JSON[map[string]string]()

	if body["status"] != "ok" {
		t.Fatalf("body = %v", body)
	}
	client.Get("/up").AssertOK()
}

func TestReadyzReportsEveryDependency(t *testing.T) {
	client := tests.New(t)

	report := client.Get("/readyz").AssertOK().JSON[health.Report]()

	if report.Status != "ok" {
		t.Fatalf("report = %+v", report)
	}
	for _, name := range []string{"database", "queue", "storage"} {
		if report.Checks[name].Status != "ok" {
			t.Fatalf("%s check = %+v", name, report.Checks[name])
		}
	}
}

func TestReadyzAnswersWhenTenancyIsOn(t *testing.T) {
	client := tests.New(t, tenancyOn, tenantStorage(t))

	client.Get("/readyz").AssertOK()
}

func TestReadyzIsUnavailableWhenAnInstalledDependencyFails(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	if _, err := db.Exec(client.Context(), "drop table jobs"); err != nil {
		t.Fatal(err)
	}

	report := client.Get("/readyz").AssertServiceUnavailable().JSON[health.Report]()

	if report.Status != "unavailable" || report.Checks["queue"].Status != "failed" {
		t.Fatalf("report = %+v", report)
	}
	if report.Checks["database"].Status != "ok" {
		t.Fatalf("database check = %+v", report.Checks["database"])
	}
}

func TestMetricsCountRequestsByRoutePattern(t *testing.T) {
	client := tests.New(t)
	client.Get("/login").AssertOK()

	client.Get("/metrics").AssertOK().
		AssertSee(`http_requests_total{method="GET",route="/login",status="200"}`)
}

func TestMetricsReportQueueBacklogAndTenantCounts(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)

	if err := client.Tick("metrics-refresh"); err != nil {
		t.Fatal(err)
	}

	client.Get("/metrics").AssertOK().AssertSee(`tenants{status="ready"}`)
}

func TestMetricsRequireTheTokenWhenSet(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"METRICS_TOKEN": "scrape-me"}))

	client.Get("/metrics").AssertUnauthorized()
	client.WithHeader("Authorization", "Bearer wrong").Get("/metrics").AssertUnauthorized()
	client.WithHeader("Authorization", "Bearer scrape-me").Get("/metrics").AssertOK()
}
