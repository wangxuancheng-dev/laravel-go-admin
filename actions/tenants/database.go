package tenants

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/internal/tenancy"
	"app/models"
)

// ErrUnusableDatabase means the new database URL can't serve the tenant: it
// can't be reached or doesn't hold a tenant schema.
var ErrUnusableDatabase = errors.New("the database can't be reached or holds no tenant schema")

// ErrDatabaseInUse means the URL already belongs to another tenant or the
// platform database; pointing a second tenant at it would share (and later
// delete) that data.
var ErrDatabaseInUse = errors.New("that database is already used by another tenant or the platform")

// ChangeDatabase points a suspended tenant at another database, such as a
// copy restored after a failover. The new database must already hold the
// tenant's schema; its data isn't copied or checked further.
func ChangeDatabase(ctx context.Context, tenant *models.Tenant, dsn string) error {
	if tenant.Status != models.TenantSuspended {
		return fmt.Errorf("actions: tenant %s must be suspended to change its database", tenant.Code)
	}
	if err := EnsureDatabaseAvailable(ctx, dsn, tenant.ID); err != nil {
		return err
	}
	if err := checkTenantDatabase(ctx, dsn); err != nil {
		return fmt.Errorf("%w: %w", ErrUnusableDatabase, err)
	}

	old, err := crypt.DecryptString(ctx, tenant.DatabaseURL)
	if err != nil {
		return err
	}
	encrypted, err := crypt.EncryptString(ctx, dsn)
	if err != nil {
		return err
	}
	// Require the tenant still be suspended with the URL we inspected, so a
	// concurrent resume or restore can't race the switch.
	n, err := db.Table("tenants").
		Where("id", "=", tenant.ID).
		Where("status", "=", models.TenantSuspended).
		Where("database_url", "=", tenant.DatabaseURL).
		Update(tenancy.Platform(ctx), db.Values{
			"database_url": encrypted,
			"db_driver":    driverOf(dsn),
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("actions: tenant %s changed while switching databases", tenant.Code)
	}
	tenant.DatabaseURL = encrypted
	tenant.DBDriver = driverOf(dsn)
	forgetTenant(ctx, *tenant)
	preserveRetiredSQLite(ctx, old)
	if err := tenancy.PoolFrom(ctx).Close(old); err != nil {
		slog.WarnContext(ctx, "Closing the previous tenant database after a switch failed.", "tenant", tenant.Code, "error", err)
	}
	return nil
}

// EnsureDatabaseAvailable refuses a DSN already used by another tenant or by
// the platform's own database.
func EnsureDatabaseAvailable(ctx context.Context, dsn string, exceptTenantID int64) error {
	if cfg := config.From(ctx); cfg != nil {
		for _, platformDSN := range []string{cfg.Database.URL, cfg.Database.WriteURL} {
			if platformDSN != "" && sameDatabase(dsn, platformDSN) {
				return ErrDatabaseInUse
			}
		}
	}
	tenants, err := model.Query[models.Tenant]().Get(tenancy.Platform(ctx))
	if err != nil {
		return err
	}
	for _, other := range tenants {
		if other.ID == exceptTenantID || other.DatabaseURL == "" || other.DatabaseURL == "unused" {
			continue
		}
		otherDSN, err := crypt.DecryptString(ctx, other.DatabaseURL)
		if err != nil {
			continue
		}
		if sameDatabase(dsn, otherDSN) {
			return ErrDatabaseInUse
		}
	}
	return nil
}

func sameDatabase(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if ap, ok := sqlitePath(a); ok {
		bp, ok := sqlitePath(b)
		return ok && absolute(ap) == absolute(bp)
	}
	if _, ok := sqlitePath(b); ok {
		return false
	}
	return a == b
}

// preserveRetiredSQLite refreshes the previous SQLite file's mtime so the
// daily orphan prune won't delete a just-replaced database until orphanGrace
// after the switch (operators may still need it to fail back).
func preserveRetiredSQLite(ctx context.Context, dsn string) {
	path, ok := sqlitePath(dsn)
	if !ok {
		return
	}
	now := time.Now()
	if err := os.Chtimes(path, now, now); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.WarnContext(ctx, "Could not touch the previous tenant SQLite file after a database switch.", "path", path, "error", err)
	}
}

// Probe checks that the tenant's own database answers and holds the tenant
// schema, such as before resuming a suspended tenant, and reports how long
// the check took.
func Probe(ctx context.Context, tenant models.Tenant) (time.Duration, error) {
	dsn, err := crypt.DecryptString(ctx, tenant.DatabaseURL)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	if err := checkTenantDatabase(ctx, dsn); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrUnusableDatabase, err)
	}
	return time.Since(start), nil
}

// checkTenantDatabase opens dsn on a connection of its own, so a bad URL never
// enters the shared pool, and looks for the tenant schema's users table.
func checkTenantDatabase(ctx context.Context, dsn string) error {
	// SQLite would create a missing file empty.
	if path, ok := sqlitePath(dsn); ok {
		if _, err := os.Stat(path); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := db.Open(db.Config{URL: dsn, Name: "tenant-check", MaxConnections: 1}, sqlite.Driver, postgres.Driver)
	if err != nil {
		return err
	}
	defer conn.Close()

	ok, err := schema.HasTable(conn.Context(ctx), "users")
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no users table")
	}
	return nil
}
