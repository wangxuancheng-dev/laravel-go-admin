package feature_test

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/actions/tenants"
	"app/internal/tenancy"
	"app/models"
)

// TestPostgresTenantLifecycle needs TEST_TENANT_POSTGRES_URL naming an empty
// database it may wipe, and pg_dump and psql on the PATH. CI provides both.
func TestPostgresTenantLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_TENANT_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set TEST_TENANT_POSTGRES_URL to run the Postgres tenant tests")
	}
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	ctx := client.Context()

	conn, err := tenancy.PoolFrom(ctx).Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Unprepared(conn.Context(ctx), "DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatal(err)
	}

	tenant, err := tenants.Create(ctx, tenants.Input{
		Code:        "acme",
		Name:        "Acme",
		DatabaseURL: dsn,
		Admin:       actions.UserInput{Name: "Owner", Email: "owner@acme.test", Password: "AcmeSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if tenant.DBDriver != "postgres" {
		t.Fatalf("driver = %q, want postgres", tenant.DBDriver)
	}
	client.NewBrowser().Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")

	backup, err := tenants.Backup(ctx, &tenant)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(backup, ".sql") {
		t.Fatalf("backup %q isn't a SQL dump", backup)
	}

	acme, err := tenancy.Enter(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.CreateUser(acme, actions.UserInput{Name: "Late", Email: "late@acme.test", Password: "late-secret"}); err != nil {
		t.Fatal(err)
	}

	if err := tenants.Restore(ctx, &tenant, backup); err != nil {
		t.Fatal(err)
	}
	if late, _ := model.Query[models.User]().Where("email", "=", "late@acme.test").Exists(acme); late {
		t.Fatal("the restore kept a user created after the backup")
	}
	if owner, _ := model.Query[models.User]().Where("email", "=", "owner@acme.test").Exists(acme); !owner {
		t.Fatal("the restore lost the tenant's administrator")
	}

	if err := tenants.Migrate(ctx, &tenant); err != nil {
		t.Fatal(err)
	}

	message, err := tenants.Delete(ctx, &tenant)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "Drop the Postgres database yourself") {
		t.Fatalf("delete said %q", message)
	}
	client.AssertDatabaseMissing("tenants", db.Values{"code": "acme"})
}
