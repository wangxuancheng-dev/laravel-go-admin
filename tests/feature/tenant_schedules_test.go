package feature_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"
	"go.laravel.com/schedule"

	"app/actions"
	"app/actions/tenants"
	"app/internal/module"
	"app/internal/tenancy"
	"app/jobs"
)

func TestEachTenantShardPartitionsReadyTenants(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })

	for _, code := range []string{"s0", "s1", "s2", "s3"} {
		if _, err := tenants.Create(client.Context(), tenants.Input{
			Code:  code,
			Name:  code,
			Admin: actions.UserInput{Name: "Owner", Email: code + "@shard.test", Password: "ShardSecret1"},
		}); err != nil {
			t.Fatal(err)
		}
	}

	var all, shard0, shard1 []string
	if err := tenancy.EachTenant(client.Context(), func(ctx context.Context) error {
		all = append(all, tenancy.From(ctx).Tenant.Code)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := tenancy.EachTenantShard(client.Context(), 0, 2, func(ctx context.Context) error {
		shard0 = append(shard0, tenancy.From(ctx).Tenant.Code)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := tenancy.EachTenantShard(client.Context(), 1, 2, func(ctx context.Context) error {
		shard1 = append(shard1, tenancy.From(ctx).Tenant.Code)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if len(shard0)+len(shard1) != len(all) {
		t.Fatalf("shard sizes %d+%d != all %d", len(shard0), len(shard1), len(all))
	}
	seen := map[string]int{}
	for _, code := range append(append([]string{}, shard0...), shard1...) {
		seen[code]++
	}
	for _, code := range all {
		if seen[code] != 1 {
			t.Fatalf("tenant %q appeared %d times across shards", code, seen[code])
		}
	}
}

func TestEnqueueTenantScheduleFansOutShardsAndRuns(t *testing.T) {
	// Not parallel: module.Register mutates the global module list.
	name := "test.fanout." + t.Name()
	var ran atomic.Int64
	module.Register(module.Module{
		Name: "test-tenant-schedule-" + t.Name(),
		TenantSchedules: []module.TenantSchedule{{
			Name:       name,
			Expression: "Every minute",
			Every:      (*schedule.Task).EveryMinute,
			Run: func(context.Context) error {
				ran.Add(1)
				return nil
			},
			SkipIfBusy: module.Bool(false),
		}},
	})

	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t),
		laraveltest.Env(map[string]string{"TENANT_SCHEDULE_SHARDS": "2"}))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	if _, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "fan",
		Name:  "Fan",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@fan.test", Password: "FanSecret12"},
	}); err != nil {
		t.Fatal(err)
	}

	fake := queuetest.New(client, queuetest.Only(jobs.DispatchTenantScheduleShard{}, jobs.RunTenantSchedule{}))
	if err := jobs.EnqueueTenantSchedule(client.Context(), name); err != nil {
		t.Fatal(err)
	}
	fake.AssertPushed(func(job queuetest.Job[jobs.DispatchTenantScheduleShard]) bool {
		return job.Job.TaskName == name && job.Job.Shards == 2
	})
	fake.AssertPushedTimes[jobs.DispatchTenantScheduleShard](2)

	for shard := 0; shard < 2; shard++ {
		queuetest.Attempt(t, client.Context(), jobs.DispatchTenantScheduleShard{
			TaskName: name, Shard: shard, Shards: 2,
		}).AssertSucceeded()
	}
	fake.AssertPushed(func(job queuetest.Job[jobs.RunTenantSchedule]) bool {
		return job.Job.TaskName == name
	})

	acme, err := tenancy.Enter(client.Context(), findTenant(t, client, "fan"))
	if err != nil {
		t.Fatal(err)
	}
	if err := (jobs.RunTenantSchedule{
		TaskName: name, Queue: "fast", Timeout: int64(time.Minute),
	}).Handle(acme); err != nil {
		t.Fatal(err)
	}
	if got := ran.Load(); got != 1 {
		t.Fatalf("ran = %d, want 1", got)
	}
}

func TestTenantScheduleSkipsWhenBusy(t *testing.T) {
	// Not parallel: module.Register mutates the global module list.
	name := "test.busy." + t.Name()
	started := make(chan struct{})
	release := make(chan struct{})
	var ran atomic.Int64
	module.Register(module.Module{
		Name: "test-tenant-busy-" + t.Name(),
		TenantSchedules: []module.TenantSchedule{{
			Name:       name,
			Expression: "Every minute",
			Every:      (*schedule.Task).EveryMinute,
			Timeout:    time.Minute,
			LockTTL:    time.Minute,
			Run: func(context.Context) error {
				ran.Add(1)
				close(started)
				<-release
				return nil
			},
		}},
	})

	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	tenant, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "busy",
		Name:  "Busy",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@busy.test", Password: "BusySecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- (jobs.RunTenantSchedule{TaskName: name, Queue: "fast", Timeout: int64(time.Minute)}).Handle(ctx)
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first run did not start")
	}

	if err := (jobs.RunTenantSchedule{TaskName: name, Queue: "fast", Timeout: int64(time.Minute)}).Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if ran.Load() != 1 {
		t.Fatalf("busy skip should not run again, ran=%d", ran.Load())
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
