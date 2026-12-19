package feature_test

import (
	"testing"

	"go.laravel.com/queuetest"

	"app/actions"
	"app/actions/tenants"
	"app/internal/tenancy"
	"app/jobs"
	"app/modules/media"
)

func TestUniqueJobsStayPerTenant(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	acme := provisionAcme(t, client)
	if _, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "globex",
		Name:  "Globex",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@globex.test", Password: "GlobexSecret1"},
	}); err != nil {
		t.Fatal(err)
	}
	globex := findTenant(t, client, "globex")

	queued := queuetest.New(client, queuetest.Only(jobs.PruneNotifications{}))
	acmeCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenancy.Dispatch(acmeCtx, jobs.PruneNotifications{}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenancy.Dispatch(acmeCtx, jobs.PruneNotifications{}); err != nil {
		t.Fatal(err)
	}
	queued.AssertPushedTimes[jobs.PruneNotifications](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.PruneNotifications]) bool {
		return job.Job.Tenant == "acme"
	})

	globexCtx, err := tenancy.Enter(client.Context(), globex)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenancy.Dispatch(globexCtx, jobs.PruneNotifications{}); err != nil {
		t.Fatal(err)
	}
	queued.AssertPushedTimes[jobs.PruneNotifications](2)
	queued.AssertPushed(func(job queuetest.Job[jobs.PruneNotifications]) bool {
		return job.Job.Tenant == "globex"
	})
}

func TestMakeSizesUniquePerFileAndChecksum(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	queued := queuetest.New(client, queuetest.Only(media.MakeSizes{}))

	job := media.MakeSizes{FileID: 7, Checksum: "aaa"}
	if _, err := tenancy.Dispatch(client.Context(), job); err != nil {
		t.Fatal(err)
	}
	if _, err := tenancy.Dispatch(client.Context(), job); err != nil {
		t.Fatal(err)
	}
	queued.AssertPushedTimes[media.MakeSizes](1)
	queued.AssertPushed(func(got queuetest.Job[media.MakeSizes]) bool {
		return got.Job.FileID == 7 && got.Job.Checksum == "aaa" && got.Job.Tenant == "default"
	})

	if _, err := tenancy.Dispatch(client.Context(), media.MakeSizes{FileID: 7, Checksum: "bbb"}); err != nil {
		t.Fatal(err)
	}
	queued.AssertPushedTimes[media.MakeSizes](2)
}
