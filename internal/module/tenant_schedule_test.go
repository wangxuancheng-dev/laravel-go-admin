package module

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/schedule"
)

func TestCheckTenantSchedulesRequiresUniqueNames(t *testing.T) {
	run := func(context.Context) error { return nil }
	every := (*schedule.Task).EveryMinute
	if err := CheckTenantSchedules([]TenantSchedule{
		{Name: "a.sync", Every: every, Run: run},
		{Name: "a.sync", Every: every, Run: run},
	}); err == nil {
		t.Fatal("duplicate names should fail")
	}
	if err := CheckTenantSchedules([]TenantSchedule{
		{Name: "a.sync", Every: every, Run: run},
		{Name: "b.sync", Every: every, Run: run},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTenantScheduleResolvesQueueTimeoutAndBusy(t *testing.T) {
	s := TenantSchedule{}
	if s.ResolvedQueue() != "fast" || s.ResolvedTimeout() != time.Minute || !s.ShouldSkipIfBusy() {
		t.Fatalf("defaults: queue=%q timeout=%s skip=%v", s.ResolvedQueue(), s.ResolvedTimeout(), s.ShouldSkipIfBusy())
	}
	s.Queue = "tenant"
	if s.ResolvedTimeout() != 3*time.Minute {
		t.Fatalf("tenant default timeout = %s", s.ResolvedTimeout())
	}
	s.SkipIfBusy = Bool(false)
	if s.ShouldSkipIfBusy() {
		t.Fatal("SkipIfBusy false should allow overlap")
	}
}
