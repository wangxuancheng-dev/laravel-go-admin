package feature_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/actions"
	"app/actions/tenants"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/models"
	"app/modules/articles"
	"app/modules/media"
	"app/tests"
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

// TestMySQLTenantAutoCreatesMissingDatabase needs TEST_TENANT_MYSQL_URL only for
// host/user/password on a server that may CREATE DATABASE. Platform and tenant
// each get a throwaway database name so the shared fixture DB is never wiped.
func TestMySQLTenantAutoCreatesMissingDatabase(t *testing.T) {
	base := os.Getenv("TEST_TENANT_MYSQL_URL")
	if base == "" {
		t.Skip("set TEST_TENANT_MYSQL_URL to run the MySQL tenant tests")
	}
	stamp := time.Now().UTC().Format("20060102150405")
	platformName := "tenant_plat_" + stamp
	tenantName := "tenant_auto_" + stamp
	platformDSN := mysqlDSNWithDatabase(t, base, platformName)
	tenantDSN := mysqlDSNWithDatabase(t, base, tenantName)
	t.Cleanup(func() {
		dropMySQLDatabase(t, base, tenantName)
		dropMySQLDatabase(t, base, platformName)
		dropMySQLTestCopies(t, base, platformName)
	})
	dropMySQLDatabase(t, base, tenantName)
	dropMySQLDatabase(t, base, platformName)

	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t),
		laraveltest.Env(map[string]string{"DATABASE_URL": platformDSN}))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })

	tenant, err := tenants.Create(client.Context(), tenants.Input{
		Code:        "autocreate",
		Name:        "Auto Create",
		DatabaseURL: tenantDSN,
		Admin:       actions.UserInput{Name: "Owner", Email: "owner@auto.test", Password: "AcmeSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if tenant.DBDriver != "mysql" {
		t.Fatalf("driver = %q, want mysql", tenant.DBDriver)
	}
	if _, err := tenants.Delete(client.Context(), &tenant); err != nil {
		t.Fatal(err)
	}
}

// TestMySQLTenantSignOutStaysInsideTheTenant covers what SQLite can't: it
// stores "tenant:1:1" in a numeric sessions.user_id, where MySQL stores 0 or
// refuses the row.
func TestMySQLTenantSignOutStaysInsideTheTenant(t *testing.T) {
	base := os.Getenv("TEST_TENANT_MYSQL_URL")
	if base == "" {
		t.Skip("set TEST_TENANT_MYSQL_URL to run the MySQL tenant tests")
	}
	name := "tenant_sess_" + time.Now().UTC().Format("20060102150405")
	t.Cleanup(func() {
		dropMySQLDatabase(t, base, name)
		dropMySQLTestCopies(t, base, name)
	})
	dropMySQLDatabase(t, base, name)

	signOutOthersInsideTheTenant(t, tests.New(t, tenancyOn, tenantStorage(t), laraveltest.Env(map[string]string{
		"DATABASE_URL":   mysqlDSNWithDatabase(t, base, name),
		"SESSION_DRIVER": "database",
	})))
}

// TestMySQLTenantCreateRefusesNonEmptyDatabase refuses a database that already
// has tables, even when it isn't registered to another tenant yet.
func TestMySQLTenantCreateRefusesNonEmptyDatabase(t *testing.T) {
	base := os.Getenv("TEST_TENANT_MYSQL_URL")
	if base == "" {
		t.Skip("set TEST_TENANT_MYSQL_URL to run the MySQL tenant tests")
	}
	name := "tenant_busy_" + time.Now().UTC().Format("20060102150405")
	dsn := mysqlDSNWithDatabase(t, base, name)
	t.Cleanup(func() { dropMySQLDatabase(t, base, name) })
	dropMySQLDatabase(t, base, name)

	admin := mysqlServerConn(t, base)
	defer admin.Close()
	if _, err := admin.Exec(context.Background(), "create database "+admin.Dialect().Quote(name)+
		" character set utf8mb4 collate utf8mb4_0900_ai_ci"); err != nil {
		t.Fatal(err)
	}
	busy, err := db.Open(db.Config{URL: dsn, Name: "tenant-busy", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := busy.Exec(context.Background(), "create table leftover (id int primary key)"); err != nil {
		busy.Close()
		t.Fatal(err)
	}
	busy.Close()

	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })

	_, err = tenants.Create(client.Context(), tenants.Input{
		Code:        "busy",
		Name:        "Busy",
		DatabaseURL: dsn,
		Admin:       actions.UserInput{Name: "Owner", Email: "owner@busy.test", Password: "AcmeSecret1"},
	})
	if !errors.Is(err, tenants.ErrDatabaseNotEmpty) {
		t.Fatalf("got %v, want ErrDatabaseNotEmpty", err)
	}
	client.AssertDatabaseMissing("tenants", db.Values{"code": "busy"})
}

func mysqlDSNWithDatabase(t *testing.T, base, name string) string {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	u.RawQuery = ""
	return u.String()
}

func mysqlServerConn(t *testing.T, base string) *db.DB {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/"
	u.RawQuery = ""
	conn, err := db.Open(db.Config{URL: u.String(), Name: "tenant-mysql-admin", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func dropMySQLDatabase(t *testing.T, base, name string) {
	t.Helper()
	conn := mysqlServerConn(t, base)
	defer conn.Close()
	_, _ = conn.Exec(context.Background(), "drop database if exists "+conn.Dialect().Quote(name))
}

// dropMySQLTestCopies drops the numbered copies (name_test_1, ...) that
// RefreshDatabase makes of a DATABASE_URL and keeps between runs: this name is
// used once, so its copies would only pile up.
func dropMySQLTestCopies(t *testing.T, base, name string) {
	t.Helper()
	conn := mysqlServerConn(t, base)
	defer conn.Close()
	ctx := context.Background()
	rows, err := conn.QueryContext(ctx, "select schema_name from information_schema.schemata where schema_name like ?", name+`\_test\_%`)
	if err != nil {
		t.Error(err)
		return
	}
	var copies []string
	for rows.Next() {
		var copy string
		if err := rows.Scan(&copy); err == nil {
			copies = append(copies, copy)
		}
	}
	_ = rows.Close()
	for _, copy := range copies {
		_, _ = conn.Exec(ctx, "drop database if exists "+conn.Dialect().Quote(copy))
	}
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
		AssertRedirect(acmeURL + "/admin/dashboard")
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

	// A table that a version after the backup added, pointing at an old one.
	if err := schema.Create(acme, "added_later", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("article_id").Constrained()
	}); err != nil {
		t.Fatal(err)
	}

	if err := tenants.Restore(ctx, &tenant, backup); err != nil {
		t.Fatal(err)
	}
	if exists, err := schema.HasTable(acme, "added_later"); err != nil || exists {
		t.Fatalf("the restore kept a table added after the backup (%v), so its migration would fail", err)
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
		file := media.MediaFile{UserID: &owner.ID, Name: "image.png", Alt: alt, Path: "media/x.png", Mime: "image/png", Size: 1}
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
		page := browser.GetJSON(acmeURL + "/admin/media?q=" + url.QueryEscape(q)).AssertOK().JSON[struct {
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
		if err := model.Create(acme, &articles.Article{UserID: &owner.ID, Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	for q, want := range map[string]int{"WEEKLY": 2, "weekly_": 1, "weekly%": 0, "story": 1} {
		got, err := queryutil.WhereStartsWith(acme, model.Query[articles.Article](), q, "title").Count(acme)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("articles starting with %q: %d, want %d", q, got, want)
		}
	}
}
