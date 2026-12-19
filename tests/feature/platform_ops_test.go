package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
)

func TestPlatformOpsIndexAndAllowlist(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.ActingAs(&admin).Get(platformURL + "/platform/ops").AssertOK().
		AssertInertia("platform/ops/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("actions", 2).Has("migrations").Has("cache_store").Etc()
		})

	if err := cache.Put(client.Context(), "ops-cache-probe", "1", time.Minute); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post(platformURL+"/platform/ops/cache_clear", url.Values{}).
		AssertRedirect("/platform/ops")
	cleared, err := cache.Has(client.Context(), "ops-cache-probe")
	if err != nil {
		t.Fatal(err)
	}
	if cleared {
		t.Fatal("cache:clear left a value in the current store")
	}
	client.ActingAs(&admin).Post(platformURL+"/platform/ops/queue_restart", url.Values{}).
		AssertRedirect("/platform/ops")
	client.ActingAs(&admin).Post(platformURL+"/platform/ops/migrate_fresh", url.Values{}).
		AssertNotFound()

	ok, err := cache.Has(client.Context(), "laravel:queue-restart")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("queue:restart signal was not written to the shared cache")
	}

	logs, err := model.Query[models.SecurityLog]().
		Where("event", "=", models.SecPlatformOpsRun).
		OrderByDesc("id").
		Limit(5).
		Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) < 2 {
		t.Fatalf("security logs = %d, want at least 2 %s rows", len(logs), models.SecPlatformOpsRun)
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/ops").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("runs", 2).
				First("runs", func(run *webtest.JSON) {
					run.Equals("action", "queue_restart").
						Equals("success", true).
						Equals("output", "Restart signal sent.").
						Etc()
				}).Etc()
		})
}

func TestPlatformOpsRunNeedsManage(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	viewer := userWith(t, client, "ops-viewer@example.com", "platform.tenants.view")

	client.ActingAs(&viewer).Get(platformURL + "/platform/ops").AssertOK()
	client.ActingAs(&viewer).Post(platformURL+"/platform/ops/cache_clear", url.Values{}).AssertForbidden()
}
