package feature_test

import (
	"context"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions/tenants"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
)

func TestTenantStorageRequiresSuspension(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	platform := client.ActingAs(&admin)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	root := t.TempDir()

	platform.Put(path+"/storage", url.Values{
		"endpoint": {"local:" + root}, "bucket": {"acme"}, "access_key": {"k"}, "secret_key": {"s"}, "path_style": {"1"},
	}).AssertStatus(409)
}

func TestTenantStorageSaveClearAndMigrate(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	platform := client.ActingAs(&admin)
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	bucketRoot := t.TempDir()

	prefix := path.Join("tenants", strconv.FormatInt(tenant.ID, 10))
	sharedKey := path.Join(prefix, "media", "seed.png")
	if err := tenancy.SharedPublicDisk().Put(client.Context(), sharedKey, []byte("png-bytes")); err != nil {
		t.Fatal(err)
	}

	platform.Post(tenantPath+"/suspension", nil).AssertRedirect(tenantPath)

	platform.Put(tenantPath+"/storage", url.Values{
		"endpoint":   {"local:" + bucketRoot},
		"bucket":     {"acme"},
		"access_key": {"key"},
		"secret_key": {"secret"},
		"path_style": {"1"},
	}).AssertRedirect(tenantPath).AssertFlash("status", i18n.T(context.Background(), "tenants.storage_saved"))

	fresh := findTenant(t, client, "acme")
	if !tenancy.StorageConfigured(fresh) {
		t.Fatal("expected storage_config saved")
	}

	platform.Get(tenantPath).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("storage.configured", true)
		props.Equals("storage.bucket", "acme")
	})

	platform.Post(tenantPath+"/operations", url.Values{"kind": {models.OperationMigrateStorage}}).
		AssertRedirect(tenantPath)
	op, err := model.Query[models.TenantOperation]().
		Where("tenant_id", "=", tenant.ID).
		Where("kind", "=", models.OperationMigrateStorage).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if op.Status != models.OperationSucceeded {
		t.Fatalf("migrate_storage status=%s message=%v", op.Status, op.Message)
	}

	copied := filepath.Join(bucketRoot, filepath.FromSlash(sharedKey))
	raw, err := os.ReadFile(copied)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "png-bytes" {
		t.Fatalf("copied %q", raw)
	}

	bound, err := tenancy.Enter(client.Context(), findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := tenancy.PublicDisk(bound).Get(bound, sharedKey)
	if err != nil || string(got) != "png-bytes" {
		t.Fatalf("tenant disk get = %q, %v", got, err)
	}

	platform.Delete(tenantPath + "/storage").AssertRedirect(tenantPath)
	if tenancy.StorageConfigured(findTenant(t, client, "acme")) {
		t.Fatal("expected storage_config cleared")
	}
}

func TestTenantStorageProbeWithoutSaving(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	platform := client.ActingAs(&admin)
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	root := t.TempDir()

	platform.Post(tenantPath+"/storage/probe", url.Values{
		"endpoint": {"local:" + root}, "bucket": {"x"}, "access_key": {"a"}, "secret_key": {"b"}, "path_style": {"1"},
	}).AssertRedirect(tenantPath).AssertFlash("status", i18n.T(context.Background(), "tenants.storage_ok"))

	if tenancy.StorageConfigured(findTenant(t, client, "acme")) {
		t.Fatal("probe must not persist storage_config")
	}
}

func TestMigrateStorageFailsWithoutConfig(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).Update(client.Context(), db.Values{"status": models.TenantSuspended}); err != nil {
		t.Fatal(err)
	}
	op, err := jobs.StartTenantOperation(client.Context(), findTenant(t, client, "acme"), models.OperationMigrateStorage, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	queuetest.Attempt(t, client.Context(), jobs.RunTenantOperation{OperationID: op.ID}).AssertSucceeded()
	client.AssertDatabaseHas("tenant_operations", db.Values{
		"id": op.ID, "status": models.OperationFailed,
	})
	failed, err := model.Query[models.TenantOperation]().Find(client.Context(), op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Message == nil || failed.Message.IsZero() {
		t.Fatal("expected failure message")
	}
}

func TestChangeStorageRejectsUnusableLocalRoot(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	platform := client.ActingAs(&admin)
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	platform.Post(tenantPath+"/suspension", nil).AssertRedirect(tenantPath)

	err := tenants.ChangeStorage(client.Context(), &tenant, tenancy.StorageConfig{
		Endpoint: "local:", Bucket: "x", AccessKey: "a", SecretKey: "b",
	})
	if err == nil {
		t.Fatal("expected error for empty local root")
	}
}
