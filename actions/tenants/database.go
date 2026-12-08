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
	"go.laravel.com/date"
	"go.laravel.com/db"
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
	if err := checkTenantDatabase(ctx, dsn, tenant); err != nil {
		return fmt.Errorf("%w: %w", ErrUnusableDatabase, err)
	}

	old := tenant.DatabaseURL.Value
	// Require the tenant still be suspended so a concurrent resume or restore
	// can't race the switch. Encrypted columns can't be matched by equality.
	n, err := db.Table("tenants").
		Where("id", "=", tenant.ID).
		Where("status", "=", models.TenantSuspended).
		Update(tenancy.Platform(ctx), db.Values{
			"database_url": crypt.NewEncrypted(dsn),
			"db_driver":    driverOf(dsn),
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("actions: tenant %s changed while switching databases", tenant.Code)
	}
	tenant.DatabaseURL = crypt.NewEncrypted(dsn)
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
		otherDSN := other.DatabaseURL.Value
		if other.ID == exceptTenantID || otherDSN == "" || otherDSN == "unused" {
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
	now := date.Now(ctx)
	if err := os.Chtimes(path, now, now); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.WarnContext(ctx, "Could not touch the previous tenant SQLite file after a database switch.", "path", path, "error", err)
	}
}

// Probe checks that the tenant's own database answers and holds the tenant
// schema, such as before resuming a suspended tenant, and reports how long
// the check took.
func Probe(ctx context.Context, tenant models.Tenant) (time.Duration, error) {
	dsn := tenant.DatabaseURL.Value
	start := date.Now(ctx)
	if err := checkTenantDatabase(ctx, dsn, &tenant); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrUnusableDatabase, err)
	}
	return date.Now(ctx).Sub(start), nil
}

type tenantIdentity struct {
	ID        int64     `json:"id"`
	TenantID  int64     `json:"tenant_id"`
	Code      string    `json:"code"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (tenantIdentity) TableName() string { return "tenant_identity" }

// stampIdentity records which platform tenant owns this database.
// An existing stamp for a different tenant is refused so a mistaken migrate
// cannot relabel someone else's restored copy.
func stampIdentity(ctx context.Context, tenant models.Tenant) error {
	now := date.Now(ctx)
	existing, err := model.Query[tenantIdentity]().First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	if db.IsNotFound(err) {
		// First stamp is the backfill path after the tenant_identity migration
		// lands on an existing tenant. Mistaken attach of someone else's DB is
		// refused by checkTenantDatabase on ChangeDatabase / Probe instead.
		return model.Create(ctx, &tenantIdentity{
			TenantID: tenant.ID, Code: tenant.Code, CreatedAt: now, UpdatedAt: now,
		})
	}
	if existing.TenantID != tenant.ID || existing.Code != tenant.Code {
		return fmt.Errorf("database already stamped for tenant %s (#%d)", existing.Code, existing.TenantID)
	}
	return model.Update(ctx, &existing, db.Values{"updated_at": now})
}

// checkTenantDatabase opens dsn on a connection of its own, so a bad URL never
// enters the shared pool, and looks for the tenant schema's users table.
// When want is set, the database must also carry that tenant's identity stamp.
func checkTenantDatabase(ctx context.Context, dsn string, want *models.Tenant) error {
	// SQLite would create a missing file empty.
	if path, ok := sqlitePath(dsn); ok {
		if _, err := os.Stat(path); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := db.Open(db.Config{URL: dsn, Name: "tenant-check", MaxConnections: 1}, tenancy.Drivers...)
	if err != nil {
		return err
	}
	defer conn.Close()

	check := conn.Context(ctx)
	ok, err := schema.HasTable(check, "users")
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no users table")
	}
	if want == nil {
		return nil
	}
	ok, err = schema.HasTable(check, "tenant_identity")
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no tenant identity stamp")
	}
	row, err := model.Query[tenantIdentity]().First(check)
	if err != nil {
		if db.IsNotFound(err) {
			return errors.New("no tenant identity stamp")
		}
		return err
	}
	if row.TenantID != want.ID || row.Code != want.Code {
		return fmt.Errorf("database belongs to tenant %s (#%d), not %s", row.Code, row.TenantID, want.Code)
	}
	return nil
}
