package tenants

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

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

// ChangeDatabase points a suspended tenant at another database, such as a
// copy restored after a failover. The new database must already hold the
// tenant's schema; its data isn't copied or checked further.
func ChangeDatabase(ctx context.Context, tenant *models.Tenant, dsn string) error {
	if tenant.Status != models.TenantSuspended {
		return fmt.Errorf("actions: tenant %s must be suspended to change its database", tenant.Code)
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
	if err := model.Update(tenancy.Platform(ctx), tenant, db.Values{
		"database_url": encrypted,
		"db_driver":    driverOf(dsn),
	}); err != nil {
		return err
	}
	forgetTenant(ctx, *tenant)
	return tenancy.PoolFrom(ctx).Close(old)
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
	conn, err := db.Open(db.Config{URL: dsn, Name: "tenant-check", MaxConnections: 1}, sqlite.Driver, postgres.Driver)
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ok, err := schema.HasTable(conn.Context(ctx), "users")
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no users table")
	}
	return nil
}
