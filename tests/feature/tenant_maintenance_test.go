package feature_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/actions/tenants"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
)

func TestMigrateTenantsRecordsAnOperationPerTenant(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)

	client.Command("tenants:migrate").AssertSuccessful()
	client.AssertDatabaseHas("tenant_operations", db.Values{
		"tenant_code": "acme", "kind": models.OperationMigrate, "status": models.OperationSucceeded,
	})

	client.Command("tenants:migrate --queue").AssertSuccessful()
	client.AssertDatabaseCount("tenant_operations", 2)
}

func TestMigrateTenantsSkipsABusyTenant(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	if err := model.Create(client.Context(), &models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationBackup, Status: models.OperationRunning,
	}); err != nil {
		t.Fatal(err)
	}

	client.Command("tenants:migrate").AssertFailed().AssertErrorOutputContains("acme")
	client.AssertDatabaseMissing("tenant_operations", db.Values{"kind": models.OperationMigrate})
}

func TestPlatformCanQueueMigrationsForEveryTenant(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	queue := queuetest.New(client)
	provisionAcme(t, client)

	client.ActingAs(&admin).From(platformURL+"/platform/tenants").
		Post(platformURL+"/platform/tenant-migrations", url.Values{}).
		AssertRedirect("/platform/operations?kind=migrate")

	client.AssertDatabaseHas("tenant_operations", db.Values{
		"tenant_code": "acme", "kind": models.OperationMigrate, "status": models.OperationQueued,
	})
	queue.AssertPushedTimes[jobs.RunTenantOperation](1)
}

func TestPlatformCanQueueMigrationsForSelectedTenants(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	queue := queuetest.New(client)
	acme := provisionAcme(t, client)
	globex, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "globex",
		Name:  "Globex",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@globex.test", Password: "GlobexSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).From(platformURL+"/platform/tenants").
		PostJSON(platformURL+"/platform/tenant-migrations", map[string]any{"ids": []int64{acme.ID}}).
		AssertRedirect("/platform/operations?kind=migrate")

	client.AssertDatabaseHas("tenant_operations", db.Values{
		"tenant_code": "acme", "kind": models.OperationMigrate, "status": models.OperationQueued,
	})
	client.AssertDatabaseMissing("tenant_operations", db.Values{
		"tenant_code": globex.Code, "kind": models.OperationMigrate,
	})
	queue.AssertPushedTimes[jobs.RunTenantOperation](1)
}

func TestPlatformTenantMigrationBatchRejectsTooManyIDs(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ids := make([]int64, 101)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	client.ActingAs(&admin).
		PostJSON(platformURL+"/platform/tenant-migrations", map[string]any{"ids": ids}).
		AssertInvalid("ids")
}

func TestPlatformQueuesOnlyBehindTenantsWhenAsked(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	queue := queuetest.New(client)
	version := tenants.SchemaVersion()
	current := models.Tenant{
		Code: "curco", Name: "Current Co", Status: models.TenantReady,
		DatabaseURL: crypt.NewEncrypted("unused"), SchemaVersion: &version,
	}
	behind := models.Tenant{
		Code: "oldco", Name: "Old Co", Status: models.TenantReady,
		DatabaseURL: crypt.NewEncrypted("unused"),
	}
	failed := models.Tenant{
		Code: "badco", Name: "Bad Co", Status: models.TenantReady,
		DatabaseURL: crypt.NewEncrypted("unused"), SchemaVersion: &version,
	}
	for _, tenant := range []*models.Tenant{&current, &behind, &failed} {
		if err := model.Create(client.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}
	if err := model.Create(client.Context(), &models.TenantOperation{
		TenantID: failed.ID, TenantCode: failed.Code,
		Kind: models.OperationMigrate, Status: models.OperationFailed,
	}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).From(platformURL+"/platform/tenants").
		PostJSON(platformURL+"/platform/tenant-migrations", map[string]any{"behind_only": true}).
		AssertRedirect("/platform/operations?kind=migrate")

	client.AssertDatabaseHas("tenant_operations", db.Values{
		"tenant_code": "oldco", "kind": models.OperationMigrate, "status": models.OperationQueued,
	})
	client.AssertDatabaseHas("tenant_operations", db.Values{
		"tenant_code": "badco", "kind": models.OperationMigrate, "status": models.OperationQueued,
	})
	client.AssertDatabaseMissing("tenant_operations", db.Values{
		"tenant_code": "curco", "kind": models.OperationMigrate, "status": models.OperationQueued,
	})
	queue.AssertPushedTimes[jobs.RunTenantOperation](2)
}

func TestTenantsStatusListsMigrationState(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	version := tenants.SchemaVersion()
	tenant := models.Tenant{
		Code: "statco", Name: "Status Co", Status: models.TenantReady,
		DatabaseURL: crypt.NewEncrypted("unused"), SchemaVersion: &version,
	}
	if err := model.Create(client.Context(), &tenant); err != nil {
		t.Fatal(err)
	}
	client.Command("tenants:status").AssertSuccessful().AssertOutputContains("statco")
}

func TestTenantCacheKeysDoNotCollide(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	globex, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "globex",
		Name:  "Globex",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@globex.test", Password: "GlobexSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	acmeCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	globexCtx, err := tenancy.Enter(client.Context(), globex)
	if err != nil {
		t.Fatal(err)
	}

	if err := tenancy.Cache(acmeCtx).Put(acmeCtx, "plan", "pro", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := tenancy.Cache(globexCtx).Get[string](globexCtx, "plan"); ok {
		t.Fatal("globex read acme's cached value")
	}
	if plan, _, _ := tenancy.Cache(acmeCtx).Get[string](acmeCtx, "plan"); plan != "pro" {
		t.Fatalf("acme's plan = %q, want pro", plan)
	}
	if got := tenancy.FilePath(acmeCtx, "avatars/1.png"); got == tenancy.FilePath(globexCtx, "avatars/1.png") {
		t.Fatalf("both tenants write to %s", got)
	}
}

func TestOrphanTenantDatabasesArePruned(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	ctx := client.Context()

	orphan := tenancy.StoragePath(ctx, "tenants", "acme-20260101000000.sqlite")
	if err := os.WriteFile(orphan, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := date.Now(ctx).Add(-48 * time.Hour)
	if err := os.Chtimes(orphan, old, old); err != nil {
		t.Fatal(err)
	}
	inUse := tenancy.StoragePath(ctx, "tenants", "acme.sqlite")
	if err := os.Chtimes(inUse, old, old); err != nil {
		t.Fatal(err)
	}

	pruned, err := tenants.PruneOrphanDatabases(ctx)
	if err != nil || pruned != 1 {
		t.Fatalf("pruned %d, %v; want 1", pruned, err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("the orphan is still there")
	}
	if _, err := os.Stat(filepath.Clean(inUse)); err != nil {
		t.Fatalf("the tenant's own database was removed: %v", err)
	}
}

func TestOrphanPruneIgnoresTenantsWithoutSQLitePaths(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	ctx := client.Context()

	other := models.Tenant{Code: "broken", Name: "Broken", Status: models.TenantReady, DatabaseURL: crypt.NewEncrypted("unused")}
	if err := model.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}

	orphan := tenancy.StoragePath(ctx, "tenants", "leftover-20260101000000.sqlite")
	if err := os.WriteFile(orphan, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := date.Now(ctx).Add(-48 * time.Hour)
	if err := os.Chtimes(orphan, old, old); err != nil {
		t.Fatal(err)
	}

	pruned, err := tenants.PruneOrphanDatabases(ctx)
	if err != nil || pruned != 1 {
		t.Fatalf("pruned %d, %v; want 1", pruned, err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("the orphan is still there")
	}
}

func TestPlatformSeedHasNoTenantData(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)

	client.AssertDatabaseMissing("permissions", db.Values{"slug": "articles.view"})
	client.AssertDatabaseHas("permissions", db.Values{"slug": "platform.tenants.view"})
	client.AssertDatabaseMissing("articles", db.Values{})
}

func TestTenantLookupIsCachedAndClearedOnChange(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	platform := client.ActingAs(&admin)
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	client.Get(acmeURL + "/login").AssertOK()

	// Host→id is cached, but status is always read from the platform DB.
	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).Update(client.Context(), db.Values{"status": models.TenantSuspended}); err != nil {
		t.Fatal(err)
	}
	client.Get(acmeURL + "/login").AssertServiceUnavailable()
	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).Update(client.Context(), db.Values{"status": models.TenantReady}); err != nil {
		t.Fatal(err)
	}
	client.Get(acmeURL + "/login").AssertOK()

	platform.Post(tenantPath+"/suspension", nil).AssertRedirect(tenantPath)
	client.Get(acmeURL + "/login").AssertServiceUnavailable().
		AssertSee("This workspace is temporarily unavailable").
		AssertDontSee("Service Unavailable")

	platform.Delete(tenantPath + "/suspension").AssertRedirect(tenantPath)
	client.Get(acmeURL + "/login").AssertOK()

	platform.Post(tenantPath+"/suspension", nil).AssertRedirect(tenantPath)
	platform.Post(tenantPath+"/operations", url.Values{"kind": {models.OperationDelete}}).
		AssertRedirect(platformURL + "/platform/tenants")
	client.Get(acmeURL + "/login").AssertNotFound()
}

func TestQueuedTenantDeleteRefusesATenantResumedSinceItWasQueued(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	op := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationDelete, Status: models.OperationQueued,
	}
	if err := model.Create(client.Context(), &op); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, client.Context(), jobs.RunTenantOperation{OperationID: op.ID}).AssertSucceeded()

	client.AssertDatabaseHas("tenant_operations", db.Values{"id": op.ID, "status": models.OperationFailed})
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "status": models.TenantReady})
	client.Get(acmeURL + "/login").AssertOK()
}
