package tenants

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"

	"app/internal/tenancy"
)

// ErrDatabaseNotEmpty means the named database already has tables, so
// provisioning would mix schemas or overwrite someone else's data.
var ErrDatabaseNotEmpty = errors.New("that database already has tables")

// ErrDatabaseCreateFailed means the database is missing and could not be
// created with the platform credentials (no privilege, wrong server, or the
// platform itself is not MySQL/Postgres).
var ErrDatabaseCreateFailed = errors.New("the database couldn't be created; create an empty database first or grant CREATE privilege on the platform database user")

// ensureServerDatabase makes sure a MySQL/MariaDB/Postgres tenant DSN points
// at an empty database, creating it with the platform DATABASE_URL credentials
// when it is missing on the same server. SQLite is handled by Create itself.
func ensureServerDatabase(ctx context.Context, tenantDSN string) error {
	if !isServerDSN(tenantDSN) {
		return nil
	}
	name, err := databaseName(tenantDSN)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	exists, err := tenantDatabaseReachable(ctx, tenantDSN)
	if err != nil {
		return err
	}
	if exists {
		return requireEmptyDatabase(ctx, tenantDSN)
	}

	platformDSN := platformServerDSN(ctx)
	switch {
	case platformDSN == "":
		return fmt.Errorf("%w: platform DATABASE_URL is not MySQL, MariaDB, or Postgres", ErrDatabaseCreateFailed)
	case !compatibleServerDrivers(tenantDSN, platformDSN):
		return fmt.Errorf("%w: tenant driver does not match the platform database", ErrDatabaseCreateFailed)
	case !sameServer(tenantDSN, platformDSN):
		return fmt.Errorf("%w: tenant host differs from the platform database host", ErrDatabaseCreateFailed)
	}
	createDSN, err := withDatabaseName(platformDSN, name)
	if err != nil {
		return err
	}
	// Keep mysql:// vs mariadb:// from the tenant form so collation matches the driver.
	if u, err := url.Parse(createDSN); err == nil {
		if t, err := url.Parse(tenantDSN); err == nil {
			u.Scheme = t.Scheme
			createDSN = u.String()
		}
	}
	if err := createServerDatabase(ctx, createDSN); err != nil {
		return fmt.Errorf("%w: %w", ErrDatabaseCreateFailed, err)
	}
	return nil
}

func isServerDSN(dsn string) bool {
	return isMySQL(dsn) || strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
}

func databaseName(dsn string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("actions: database URL isn't valid: %w", err)
	}
	name := strings.TrimPrefix(u.Path, "/")
	name, _, _ = strings.Cut(name, "?")
	if name == "" {
		return "", errors.New("actions: database URL doesn't name a database")
	}
	return name, nil
}

func withDatabaseName(dsn, name string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	u.Path = "/" + name
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func platformServerDSN(ctx context.Context) string {
	cfg := config.From(ctx)
	if cfg == nil {
		return ""
	}
	for _, dsn := range []string{cfg.Database.WriteURL, cfg.Database.URL} {
		if dsn != "" && isServerDSN(dsn) {
			return dsn
		}
	}
	return ""
}

func sameServer(a, b string) bool {
	au, aerr := url.Parse(a)
	bu, berr := url.Parse(b)
	if aerr != nil || berr != nil {
		return false
	}
	return strings.EqualFold(au.Hostname(), bu.Hostname()) &&
		defaultPort(au) == defaultPort(bu)
}

func defaultPort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	switch strings.ToLower(u.Scheme) {
	case "postgres", "postgresql":
		return "5432"
	case "mysql", "mariadb":
		return "3306"
	}
	return ""
}

func compatibleServerDrivers(tenantDSN, platformDSN string) bool {
	if isMySQL(tenantDSN) {
		return isMySQL(platformDSN)
	}
	return (strings.HasPrefix(tenantDSN, "postgres://") || strings.HasPrefix(tenantDSN, "postgresql://")) &&
		(strings.HasPrefix(platformDSN, "postgres://") || strings.HasPrefix(platformDSN, "postgresql://"))
}

func tenantDatabaseReachable(ctx context.Context, dsn string) (bool, error) {
	conn, err := db.Open(db.Config{URL: dsn, Name: "tenant-ensure", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if _, err := conn.Exec(ctx, "select 1"); err != nil {
		if db.FailureOf(err) == db.MissingDatabase {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func requireEmptyDatabase(ctx context.Context, dsn string) error {
	conn, err := db.Open(db.Config{URL: dsn, Name: "tenant-empty-check", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		return err
	}
	defer conn.Close()

	count, err := userTableCount(conn.Context(ctx), dsn)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrDatabaseNotEmpty
	}
	return nil
}

func userTableCount(ctx context.Context, dsn string) (int, error) {
	if isMySQL(dsn) {
		return db.Table("information_schema.tables").
			WhereRaw("table_schema = database()").
			Count(ctx)
	}
	return db.Table("information_schema.tables").
		WhereRaw("table_schema not in ('pg_catalog', 'information_schema')").
		Count(ctx)
}

// createServerDatabase creates the database named by dsn using that URL's
// credentials. MySQL/MariaDB get utf8mb4 and a case-insensitive collation;
// Postgres uses the framework helper.
func createServerDatabase(ctx context.Context, dsn string) error {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		return db.CreateDatabase(ctx, db.Config{URL: dsn}, tenancy.Drivers...)
	}

	name, err := databaseName(dsn)
	if err != nil {
		return err
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	server := *u
	server.Path = "/"
	server.RawQuery = ""
	conn, err := db.Open(db.Config{URL: server.String(), Name: "tenant-create-db", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		return err
	}
	defer conn.Close()

	collation := "utf8mb4_0900_ai_ci"
	if strings.HasPrefix(dsn, "mariadb://") {
		collation = "utf8mb4_uca1400_ai_ci"
	}
	quoted := conn.Dialect().Quote(name)
	_, err = conn.Exec(ctx, "create database "+quoted+" character set utf8mb4 collate "+collation)
	if err != nil {
		// Another process may have created it; accept only when empty.
		if reachable, reachErr := tenantDatabaseReachable(ctx, dsn); reachErr == nil && reachable {
			return requireEmptyDatabase(ctx, dsn)
		}
		return err
	}
	return nil
}
