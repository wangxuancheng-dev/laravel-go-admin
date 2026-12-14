package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/internal/selfcheck"
	"app/internal/tenancy"
	"app/jobs"
	"app/tests"
)

func TestPlatformSystemCheckStoresTheReport(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.ActingAs(&admin).Post(platformURL+"/platform/ops/self-check", url.Values{}).
		AssertRedirect("/platform/ops?tab=checks")

	client.ActingAs(&admin).Get(platformURL + "/platform/ops?tab=checks").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("self_check", func(report *webtest.JSON) {
				report.Has("ran_at").Has("results").Etc()
			}).Etc()
		})
}

func TestPlatformSystemCheckNeedsManage(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	viewer := userWith(t, client, "ops-viewer@example.com", "platform.tenants.view")

	client.ActingAs(&viewer).Post(platformURL+"/platform/ops/self-check", url.Values{}).AssertForbidden()
}

func TestSystemCheckSkipsTheWorkerWithoutAQueueBackend(t *testing.T) {
	t.Parallel()
	client := tests.New(t)

	worker := systemCheck(t, selfcheck.Run(client.Context()), "Queue worker")
	if worker.Status != selfcheck.StatusSkipped {
		t.Fatalf("worker = %+v, want skipped for the sync driver", worker)
	}
}

// Not parallel: it shortens selfcheck.WorkerWait, a package variable.
func TestSystemCheckFailsTheWorkerWhenNothingRunsTheProbe(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	restore := selfcheck.WorkerWait
	selfcheck.WorkerWait = 200 * time.Millisecond
	t.Cleanup(func() { selfcheck.WorkerWait = restore })

	results := selfcheck.Run(client.Context())

	worker := systemCheck(t, results, "Queue worker")
	if worker.Status != selfcheck.StatusFailed || !strings.Contains(worker.Error.String(), "no worker ran the probe") {
		t.Fatalf("worker = %+v", worker)
	}
	if connection := systemCheck(t, results, "Queue connection"); connection.Status != selfcheck.StatusOK {
		t.Fatalf("queue connection = %+v, want ok: the database accepted the probe", connection)
	}
}

func TestWorkerProbeJobWritesItsMarker(t *testing.T) {
	t.Parallel()
	client := tests.New(t)

	client.Attempt(jobs.WorkerProbe{Token: "probe-1"}).AssertSucceeded()

	ran, err := tenancy.SharedCache(client.Context()).Has(client.Context(), jobs.WorkerProbeKey("probe-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("the probe job didn't write its marker")
	}
}

func systemCheck(t *testing.T, results []selfcheck.Result, name string) selfcheck.Result {
	t.Helper()
	for _, result := range results {
		if result.Name == name {
			return result
		}
	}
	t.Fatalf("no system check named %q in %+v", name, results)
	return selfcheck.Result{}
}
