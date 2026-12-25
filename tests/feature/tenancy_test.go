package feature_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/actions/tenants"
	"app/database/factories"
	"app/internal/module"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/tests"
)

func TestUnknownHostReturnsNotFoundWhenTenancyEnabled(t *testing.T) {
	t.Parallel()
	client := tests.New(t, tenancyOn)

	client.Get("http://unknown.tenants.test/login").AssertNotFound()
	client.Get(platformURL + "/login").AssertOK()
}

func TestPlatformConsoleRequiresTenantPermission(t *testing.T) {
	t.Parallel()
	client := tests.New(t, tenancyOn)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get(platformURL + "/platform/tenants").AssertForbidden()
}

func TestTenantRoutesAreHiddenOnPlatformHost(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	platform := client.ActingAs(&admin)

	platform.Get(platformURL + "/platform/tenants").AssertOK().AssertInertia("platform/tenants/Index")
	platform.Get(platformURL + "/admin/articles").AssertNotFound()
}

func TestTenantCodeMustBeASlug(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.ActingAs(&admin).
		Post(platformURL+"/platform/tenants", url.Values{"code": {"../evil"}, "name": {"Evil"}}).
		AssertInvalid("code")
}

func TestTenantLifecycle(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	platform := client.ActingAs(&admin)

	platform.PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code":           "acme",
		"name":           "Acme",
		"domains":        []string{"acme.example.org"},
		"admin_name":     "Acme Admin",
		"admin_email":    "owner@acme.test",
		"admin_password": "AcmeSecret1",
	}).AssertRedirect(platformURL + "/platform/tenants/1")

	tenant := findTenant(t, client, "acme")
	if tenant.Status != models.TenantReady {
		t.Fatalf("status = %q, want ready", tenant.Status)
	}
	if tenant.SchemaVersion == nil || *tenant.SchemaVersion != tenants.SchemaVersion() {
		t.Fatalf("schema_version = %v, want %s", tenant.SchemaVersion, tenants.SchemaVersion())
	}
	client.AssertDatabaseHas("tenant_domains", db.Values{"tenant_id": tenant.ID, "host": "acme.example.org"})
	client.Get("http://acme.example.org/login").AssertOK()

	acme := client.NewBrowser()
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	acme.Get(acmeURL + "/admin/dashboard").AssertOK()

	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	platform.Put(tenantPath+"/plan", url.Values{"plan": {"pro"}}).AssertRedirect(tenantPath)
	operate := func(kind, backup string) {
		t.Helper()
		platform.Post(tenantPath+"/operations", url.Values{"kind": {kind}, "backup": {backup}}).AssertRedirect(tenantPath)
	}

	operate(models.OperationMigrate, "")
	operate(models.OperationBackup, "")
	client.AssertDatabaseHas("tenant_operations", db.Values{"kind": models.OperationMigrate, "status": models.OperationSucceeded})
	client.AssertDatabaseHas("tenant_operations", db.Values{"kind": models.OperationBackup, "status": models.OperationSucceeded})

	backups, err := tenants.ListBackups(client.Context(), "acme")
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v, %v; want one", backups, err)
	}

	operate(models.OperationRestore, backups[0].Name)
	client.AssertDatabaseMissing("tenant_operations", db.Values{"kind": models.OperationRestore})

	platform.Post(tenantPath+"/suspension", nil).AssertRedirect(tenantPath)
	client.Get(acmeURL + "/login").AssertServiceUnavailable()

	operate(models.OperationRestore, backups[0].Name)
	client.AssertDatabaseHas("tenant_operations", db.Values{"kind": models.OperationRestore, "status": models.OperationSucceeded})
	if restored := findTenant(t, client, "acme"); restored.DatabaseURL.Value == tenant.DatabaseURL.Value {
		t.Fatal("restore kept the old database file")
	}

	platform.Delete(tenantPath + "/suspension").AssertRedirect(tenantPath)
	client.NewBrowser().Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")

	platform.Post(tenantPath+"/suspension", nil).AssertRedirect(tenantPath)
	platform.Post(tenantPath+"/operations", url.Values{"kind": {models.OperationDelete}}).
		AssertRedirect(platformURL + "/platform/tenants")
	client.AssertDatabaseMissing("tenants", db.Values{"code": "acme"})
	client.AssertDatabaseMissing("tenant_domains", db.Values{"host": "acme.example.org"})
	client.Get(acmeURL + "/login").AssertNotFound()

	if backups, _ := tenants.ListBackups(client.Context(), "acme"); len(backups) != 0 {
		t.Fatalf("deleted tenant code must not list live backups, got %d", len(backups))
	}
	retired, err := filepath.Glob(filepath.Join(tenancy.StoragePath(client.Context(), "backups", "tenants"), "acme.retired.*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(retired) < 2 {
		t.Fatalf("got %d retired backup files, want the final backup kept aside", len(retired))
	}
}

func TestTenantRunsOneOperationAtATime(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	tenant := models.Tenant{Code: "acme", Name: "Acme", Status: models.TenantReady, DatabaseURL: crypt.NewEncrypted("unused")}
	if err := model.Create(client.Context(), &tenant); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationBackup, Status: models.OperationRunning,
	}); err != nil {
		t.Fatal(err)
	}

	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	client.ActingAs(&admin).
		Post(tenantPath+"/operations", url.Values{"kind": {models.OperationMigrate}}).
		AssertRedirect(tenantPath)
	client.AssertDatabaseMissing("tenant_operations", db.Values{"kind": models.OperationMigrate})
}

func TestTenantResumeRefusesWhileBusy(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	tenant := provisionAcme(t, client)
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	platform := client.ActingAs(&admin)
	platform.Post(tenantPath+"/suspension", nil).AssertRedirect(tenantPath)
	if err := model.Create(client.Context(), &models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationRestore, Status: models.OperationRunning,
	}); err != nil {
		t.Fatal(err)
	}
	platform.Delete(tenantPath+"/suspension").AssertRedirect(tenantPath).
		AssertFlash("error", "Another operation on this tenant hasn't finished yet.")
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "status": models.TenantSuspended})
}

func TestCreateRefusesLeftoverSQLiteFile(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	dir := tenancy.StoragePath(client.Context(), "tenants")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(dir, "reuse.sqlite")
	if err := os.WriteFile(leftover, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "reuse",
		Name:  "Reuse",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@reuse.test", Password: "ReuseSecret1"},
	})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("Create error = %v, want leftover sqlite refusal", err)
	}
}

func TestTenantJobsRunInTheirTenantsDatabase(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	tenant, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "acme",
		Name:  "Acme",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@acme.test", Password: "AcmeSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	job := jobs.PruneOperationLogs{Days: 90}
	client.Attempt(job).AssertFailedWith(tenancy.ErrNoTenant)

	acme, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	oldLog(t, acme)
	oldLog(t, client.Context())

	if _, err := tenancy.Dispatch(acme, job); err != nil {
		t.Fatal(err)
	}
	if n, _ := model.Query[models.OperationLog]().Count(acme); n != 0 {
		t.Fatalf("tenant still has %d old logs", n)
	}
	if n, _ := model.Query[models.OperationLog]().Count(client.Context()); n != 1 {
		t.Fatalf("platform has %d logs, want its own log left alone", n)
	}
}

func oldLog(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := model.Create(ctx, &models.OperationLog{Method: "POST", Path: "/old", Status: 200}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE operation_logs SET created_at = ?", date.Now(ctx).AddDate(-1, 0, 0)); err != nil {
		t.Fatal(err)
	}
}
func TestJobsMustBindATenantOrThePlatform(t *testing.T) {
	t.Parallel()
	all := append(slices.Clone(jobs.All), module.Jobs()...)
	if err := tenancy.CheckJobs(all); err != nil {
		t.Fatal(err)
	}
	if len(module.Jobs()) == 0 {
		t.Fatal("expected modules to register jobs (media, announcements)")
	}
	if err := tenancy.CheckJobs([]any{unscopedJob{}}); err == nil {
		t.Fatal("an unscoped job passed the check")
	}
}

type unscopedJob struct{}

func (unscopedJob) Handle(context.Context) error { return nil }

func findTenant(t *testing.T, client *laraveltest.Client, code string) models.Tenant {
	t.Helper()
	tenant, err := model.Query[models.Tenant]().Where("code", "=", code).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return tenant
}

func TestSessionFromAnotherTenantIsLoggedOut(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.WithSession(map[string]any{"tenancy.console": "tenant:99"}).ActingAs(&admin).
		Get(platformURL + "/platform/dashboard").
		AssertRedirect(platformURL + "/login")
}

func TestSessionWithoutConsoleBindingIsLoggedOut(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	// A session user id without tenancy.console (and without remember_web) must
	// not be re-bound to whatever host is hit — especially under SESSION_DOMAIN.
	client.WithSession(map[string]any{"_auth.web.id": strconv.FormatInt(admin.ID, 10)}).
		ActingAs(&admin).
		Get(platformURL + "/platform/dashboard").
		AssertRedirect(platformURL + "/login")
}

func TestFailedProvisioningRemovesTheTenant(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.ActingAs(&admin).PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code":           "broken",
		"name":           "Broken",
		"database_url":   "postgres://nobody:wrong@127.0.0.1:1/missing",
		"admin_name":     "Owner",
		"admin_email":    "owner@broken.test",
		"admin_password": "Password123",
	}).AssertInvalid("database_url")

	client.AssertDatabaseMissing("tenants", db.Values{"code": "broken"})
}

func TestTenantCanBeCreatedAgainAfterProvisioningFailed(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	in := tenants.Input{Code: "retry", Name: "Retry", Domains: []string{"retry.example"}, Admin: actions.UserInput{
		// bcrypt refuses more than 72 bytes, after the database is made.
		Name: "Owner", Email: "owner@retry.test", Password: strings.Repeat("Aa1", 60),
	}}
	if _, err := tenants.Create(client.Context(), in); err == nil {
		t.Fatal("expected provisioning to fail")
	}
	in.Admin.Password = "Password123"
	tenant, err := tenants.Create(client.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !tenant.IsServing() {
		t.Fatalf("status = %s", tenant.Status)
	}
}

func TestSigningOutOtherSessionsStaysInsideTheTenant(t *testing.T) {
	t.Parallel()
	signOutOthersInsideTheTenant(t, tests.New(t, tenancyOn, tenantStorage(t),
		laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"})))
}

func signOutOthersInsideTheTenant(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	client.Command("admin:create --name Ops --email ops@example.com --password OpsSecret1").AssertSuccessful()
	provisionAcme(t, client)

	operator := client.NewBrowser()
	operator.Post(platformURL+"/login", url.Values{"email": {"ops@example.com"}, "password": {"OpsSecret1"}}).
		AssertRedirect(platformURL + "/platform/dashboard")
	ownerElsewhere := client.NewBrowser()
	ownerElsewhere.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")

	// The tenant owner and the platform operator are both user 1 of their database.
	owner.Post(acmeURL+"/admin/profile/sessions/logout-others", nil).AssertRedirect("/admin/profile")

	ownerElsewhere.Get(acmeURL + "/admin/dashboard").AssertRedirect(acmeURL + "/login")
	operator.Get(platformURL + "/platform/users").AssertOK().AssertInertia("admin/users/Index")
}

func TestThrottlesCountEachTenantsUsersSeparately(t *testing.T) {
	t.Parallel()
	client := tests.New(t, tenancyOn, tenantStorage(t))
	client.Command("admin:create --name Ops --email ops@example.com --password OpsSecret1").AssertSuccessful()
	provisionAcme(t, client)

	operator := client.NewBrowser()
	operator.Post(platformURL+"/login", url.Values{"email": {"ops@example.com"}, "password": {"OpsSecret1"}}).
		AssertRedirect(platformURL + "/platform/dashboard")
	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")

	// The tenant owner and the platform operator are both user 1 of their database.
	for range 6 {
		operator.Post(platformURL+"/email/verification-notification", nil)
	}
	operator.Post(platformURL+"/email/verification-notification", nil).AssertTooManyRequests()
	owner.Post(acmeURL+"/email/verification-notification", nil).AssertOK()
}
