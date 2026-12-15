package tenancy

import (
	"context"
	"testing"

	"app/internal/module"
	"app/models"
)

func TestFilePathDropsParentSegments(t *testing.T) {
	ctx := withState(context.Background(), State{
		Tenant: &models.Tenant{ID: 1},
		Scope:  module.Tenant,
	})
	got := FilePath(ctx, "../2/secret.txt")
	if got != "tenants/1/2/secret.txt" {
		t.Fatalf("got %q", got)
	}
	got = FilePath(ctx, "avatars/../../2/x")
	if got != "tenants/1/avatars/2/x" {
		t.Fatalf("got %q", got)
	}
}

func TestFilePathPlatformAlsoSanitizes(t *testing.T) {
	ctx := withState(context.Background(), State{Scope: module.Platform})
	got := FilePath(ctx, "../etc/passwd")
	if got != "platform/etc/passwd" {
		t.Fatalf("got %q", got)
	}
}
