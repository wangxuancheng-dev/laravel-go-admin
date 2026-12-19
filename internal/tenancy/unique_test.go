package tenancy

import (
	"context"
	"testing"

	"app/internal/module"
	"app/models"
)

type stampedJob struct {
	Job
	ID int64
}

type stampedConsoleJob struct {
	ConsoleJob
	ID int64
}

func TestUniqueKeyIncludesTheTenant(t *testing.T) {
	if got := UniqueKey("acme", "12", "abc"); got != "acme:12:abc" {
		t.Fatalf("got %q", got)
	}
	if got := UniqueKey(""); got != "default" {
		t.Fatalf("got %q", got)
	}
}

func TestWithTenantStampsTheBoundTenantCode(t *testing.T) {
	ctx := withState(context.Background(), State{
		Scope:  module.Tenant,
		Tenant: &models.Tenant{ID: 1, Code: "acme"},
	})
	job := withTenant(ctx, stampedJob{ID: 9}).(stampedJob)
	if job.Tenant != "acme" || job.ID != 9 {
		t.Fatalf("got %+v", job)
	}

	kept := withTenant(ctx, stampedJob{Job: Job{Tenant: "globex"}, ID: 9}).(stampedJob)
	if kept.Tenant != "globex" {
		t.Fatalf("kept %q", kept.Tenant)
	}

	platform := withState(context.Background(), State{Scope: module.Platform})
	console := withTenant(platform, stampedConsoleJob{ID: 3}).(stampedConsoleJob)
	if console.Tenant != "platform" {
		t.Fatalf("console tenant %q", console.Tenant)
	}
}
