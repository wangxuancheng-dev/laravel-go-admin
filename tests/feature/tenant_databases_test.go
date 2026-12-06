package feature_test

import (
	"context"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/actions/tenants"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/models"
	"app/modules/articles"
	"app/modules/media"
)

// TestPostgresTenantLifecycle needs TEST_TENANT_POSTGRES_URL naming an empty
// database it may wipe, and pg_dump and psql on the PATH. CI provides both.
func TestPostgresTenantLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_TENANT_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set TEST_TENANT_POSTGRES_URL to run the Postgres tenant tests")
	}
	tenantLifecycleOn(t, dsn, "postgres", "Drop the Postgres database yourself", func(ctx context.Context) error {
		_, err := db.Unprepared(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public")
		return err
	})
}

// TestMySQLTenantLifecycle needs TEST_TENANT_MYSQL_URL naming a database it
// may wipe, such as mysql://root:secret@127.0.0.1:3306/tenant_ci, and
// mysqldump and mysql on the PATH. CI provides both.
func TestMySQLTenantLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_TENANT_MYSQL_URL")
	if dsn == "" {
		t.Skip("set TEST_TENANT_MYSQL_URL to run the MySQL tenant tests")
	}
	tenantLifecycleOn(t, dsn, "mysql", "Drop the MySQL database yourself", func(ctx context.Context) error {
		tables, err := db.Table("information_schema.tables").
			WhereRaw("table_schema = database()").
			Pluck[string](ctx, "table_name")
		if err != nil {
			return err
		}
		statements := []string{"SET FOREIGN_KEY_CHECKS = 0"}
		for _, table := range tables {
			statements = append(statements, "DROP TABLE `"+table+"`")
		}
		statements = append(statements, "SET FOREIGN_KEY_CHECKS = 1")
		for _, statement := range statements {
			if _, err := db.Exec(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
}

// tenantLifecycleOn provisions a tenant on the database dsn names after wipe
// empties it, then backs it up, restores, migrates, searches its media and
// deletes it.
func tenantLifecycleOn(t *testing.T, dsn, driver, deleteMessage string, wipe func(context.Context) error) {
	t.Helper()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	ctx := client.Context()

	conn, err := tenancy.PoolFrom(ctx).Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := wipe(conn.Context(ctx)); err != nil {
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
	if tenant.DBDriver != driver {
		t.Fatalf("driver = %q, want %s", tenant.DBDriver, driver)
	}
	browser := client.NewBrowser()
	browser.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")
	searchesMediaIn(t, ctx, tenant, browser)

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
	if !strings.Contains(message, deleteMessage) {
		t.Fatalf("delete said %q", message)
	}
	client.AssertDatabaseMissing("tenants", db.Values{"code": "acme"})
}

// searchesMediaIn runs the library search, which each database runs its own
// way, against the tenant's real database.
func searchesMediaIn(t *testing.T, ctx context.Context, tenant models.Tenant, browser *laraveltest.Client) {
	t.Helper()
	acme, err := tenancy.Enter(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := model.Query[models.User]().Where("email", "=", "owner@acme.test").First(acme)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, alt := range []string{"", "Summer beach", ""} {
		file := media.MediaFile{UserID: owner.ID, Name: "image.png", Alt: alt, Path: "media/x.png", Mime: "image/png", Size: 1}
		if err := model.Create(acme, &file); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, file.ID)
	}
	if err := model.Create(acme, &media.MediaUsage{MediaFileID: ids[2], UsableType: "article", UsableID: 1, Label: "Summer_sale 50%"}); err != nil {
		t.Fatal(err)
	}

	found := func(q string) []int64 {
		t.Helper()
		page := browser.GetJSON(acmeURL + "/media?q=" + url.QueryEscape(q)).AssertOK().JSON[struct {
			Data []struct {
				ID int64 `json:"id"`
			} `json:"data"`
		}]()
		var got []int64
		for _, file := range page.Data {
			got = append(got, file.ID)
		}
		return got
	}
	for q, want := range map[string][]int64{
		"summer":       {ids[2], ids[1]},
		"summer_sale":  {ids[2]},
		"summer%":      nil,
		"IMAGE":        {ids[2], ids[1], ids[0]},
		"article name": nil,
	} {
		if got := found(q); !slices.Equal(got, want) {
			t.Errorf("q=%q found %v, want %v", q, got, want)
		}
	}
	for _, title := range []string{"Weekly Update", "weekly_notes", "Story"} {
		if err := model.Create(acme, &articles.Article{UserID: owner.ID, Title: title, Slug: strings.ToLower(strings.ReplaceAll(title, "_", "-"))}); err != nil {
			t.Fatal(err)
		}
	}
	for q, want := range map[string]int{"WEEKLY": 2, "weekly_": 1, "weekly%": 0, "story": 1} {
		got, err := queryutil.WhereStartsWith(acme, model.Query[articles.Article](), q, "title", "slug").Count(acme)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("articles starting with %q: %d, want %d", q, got, want)
		}
	}
}
