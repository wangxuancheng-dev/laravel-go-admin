package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/actions/tenants"
	"app/commands"
	"app/internal/features"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
)

func TestTenantBackupsGoToTheConfiguredDisk(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t),
		laraveltest.FakeDisk("s3"),
		laraveltest.Env(map[string]string{"AWS_BUCKET": "backups", "TENANT_BACKUP_DISK": "s3"}),
	)
	tenant := provisionAcme(t, client)
	ctx := client.Context()
	setLimit(t, client, "pro", quota.BackupsKept, 2)

	var names []string
	for range 3 {
		name, err := tenants.Backup(ctx, &tenant)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
		client.Travel(time.Second)
	}

	disk := client.Disk("s3")
	disk.AssertMissing("tenants/acme/" + names[0])
	disk.AssertExists("tenants/acme/" + names[1])
	disk.AssertExists("tenants/acme/" + names[2])

	if err := tenants.Restore(ctx, &tenant, names[2]); err != nil {
		t.Fatal(err)
	}
	acme, err := tenancy.Enter(ctx, findTenant(t, client, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if exists, _ := model.Query[models.User]().Where("email", "=", "owner@acme.test").Exists(acme); !exists {
		t.Fatal("the restored database lost the tenant's administrator")
	}
}

func TestPlatformOperatorCanDownloadATenantBackup(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	name, err := tenants.Backup(client.Context(), &tenant)
	if err != nil {
		t.Fatal(err)
	}

	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10) + "/backups/" + name + "/download"
	download := client.ActingAs(&admin).Get(path).AssertOK()
	if len(download.Body) == 0 {
		t.Fatal("the download is empty")
	}
	client.ActingAs(&admin).
		Get(platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10) + "/backups/missing.sql/download").
		AssertNotFound()
}

func TestDailyBackupQueuesEveryReadyTenantWhateverItsPlan(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t),
		laraveltest.Env(map[string]string{"TENANT_BACKUP_DAILY": "true"}),
	)
	tenant := provisionAcme(t, client)
	if err := features.SetPlan(client.Context(), &tenant, "free", nil, nil); err != nil {
		t.Fatal(err)
	}

	if err := commands.BackupTenants(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("tenant_operations", db.Values{
		"tenant_code": "acme", "kind": models.OperationBackup, "status": models.OperationSucceeded,
	})
	if backups, _ := tenants.ListBackups(client.Context(), "acme"); len(backups) != 1 {
		t.Fatalf("got %d backups, want 1", len(backups))
	}
}

func provisionAcme(t *testing.T, client *laraveltest.Client) models.Tenant {
	t.Helper()
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	tenant, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "acme",
		Name:  "Acme",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@acme.test", Password: "AcmeSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(client.Context(), &tenant, db.Values{"plan": "pro"}); err != nil {
		t.Fatal(err)
	}
	tenant.Plan = "pro"
	return tenant
}

// setLimit saves one plan limit, leaving the rest at their defaults.
func setLimit(t *testing.T, client *laraveltest.Client, plan, slug string, value int) {
	t.Helper()
	matrix := quota.Matrix(client.Context())
	matrix[plan][slug] = value
	if err := quota.SaveMatrix(client.Context(), matrix); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { quota.Invalidate(client.Context()) })
}
