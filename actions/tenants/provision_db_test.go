package tenants

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/internal/tenancy"
)

func TestSameServerComparesHostAndDefaultPort(t *testing.T) {
	if !sameServer("mysql://root@127.0.0.1:3306/a", "mysql://root@127.0.0.1/b") {
		t.Fatal("3306 should match the MySQL default port")
	}
	if sameServer("mysql://root@127.0.0.1:3306/a", "mysql://root@db.internal:3306/a") {
		t.Fatal("different hosts must not match")
	}
	if !sameServer("postgres://u@localhost:5432/a", "postgres://u@localhost/b") {
		t.Fatal("5432 should match the Postgres default port")
	}
}

func TestWithDatabaseNameReplacesPath(t *testing.T) {
	got, err := withDatabaseName("mysql://root:secret@127.0.0.1:3306/platform?tls=false", "tenant_acme")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != "/tenant_acme" || u.RawQuery != "" {
		t.Fatalf("got %q", got)
	}
}

func TestCreateServerDatabaseAndEmptyChecks(t *testing.T) {
	base := os.Getenv("TEST_TENANT_MYSQL_URL")
	if base == "" {
		t.Skip("set TEST_TENANT_MYSQL_URL to run MySQL provision database tests")
	}

	name := "tenant_ensure_" + time.Now().UTC().Format("20060102150405")
	dsn, err := withDatabaseName(base, name)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	t.Cleanup(func() { dropMySQLDatabase(t, base, name) })

	if err := createServerDatabase(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	if err := requireEmptyDatabase(ctx, dsn); err != nil {
		t.Fatalf("fresh database should be empty: %v", err)
	}

	conn, err := db.Open(db.Config{URL: dsn, Name: "tenant-ensure-test", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "create table leftover (id int primary key)"); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	conn.Close()

	if err := requireEmptyDatabase(ctx, dsn); err != ErrDatabaseNotEmpty {
		t.Fatalf("got %v, want ErrDatabaseNotEmpty", err)
	}
}

func dropMySQLDatabase(t *testing.T, base, name string) {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/"
	u.RawQuery = ""
	conn, err := db.Open(db.Config{URL: u.String(), Name: "tenant-drop-db", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		t.Log(err)
		return
	}
	defer conn.Close()
	_, _ = conn.Exec(context.Background(), "drop database if exists "+conn.Dialect().Quote(name))
}

func TestEnsureServerDatabaseNeedsPlatformOnSameServer(t *testing.T) {
	// Without a platform MySQL/Postgres URL on the context, a missing database
	// cannot be auto-created.
	dsn := "mysql://root:secret@127.0.0.1:3306/definitely_missing_" + strings.ReplaceAll(t.Name(), "/", "_")
	err := ensureServerDatabase(context.Background(), dsn)
	if err == nil {
		t.Fatal("expected an error")
	}
}
