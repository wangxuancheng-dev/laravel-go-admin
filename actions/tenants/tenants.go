package tenants

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/database/migrations"
	"app/events"
	"app/internal/module"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
)

type Input struct {
	Code    string
	Name    string
	Domains []string
	// DatabaseURL defaults to a SQLite file under tenant storage.
	DatabaseURL string
	Admin       actions.UserInput
}

// Create registers the tenant on the platform database, then provisions
// its own database with the schema, permissions and first administrator. If
// provisioning fails the registration is removed, so the operator can retry.
func Create(ctx context.Context, in Input) (models.Tenant, error) {
	platform := tenancy.Platform(ctx)

	dsn := in.DatabaseURL
	if dsn == "" {
		var err error
		if dsn, err = newSQLiteDatabase(ctx, in.Code, ""); err != nil {
			return models.Tenant{}, err
		}
		// A leftover file from failover/delete must not become the new tenant's DB.
		if path, ok := sqlitePath(dsn); ok {
			if _, err := os.Stat(path); err == nil {
				return models.Tenant{}, fmt.Errorf("actions: sqlite database %s already exists", path)
			}
		}
	} else if err := EnsureDatabaseAvailable(ctx, dsn, 0); err != nil {
		return models.Tenant{}, err
	} else if err := ensureServerDatabase(ctx, dsn); err != nil {
		return models.Tenant{}, err
	}
	tenant := models.Tenant{
		Code:        in.Code,
		Name:        in.Name,
		Status:      models.TenantPending,
		DBDriver:    driverOf(dsn),
		DatabaseURL: crypt.NewEncrypted(dsn),
	}
	err := db.Transaction(platform, func(ctx context.Context) error {
		if err := model.Create(ctx, &tenant); err != nil {
			return err
		}
		now := date.Now(ctx).UTC()
		for i, host := range in.Domains {
			domain := models.TenantDomain{
				TenantID:   tenant.ID,
				Host:       host,
				IsPrimary:  i == 0,
				Status:     models.DomainVerified,
				VerifiedAt: &now,
			}
			if err := model.Create(ctx, &domain); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return models.Tenant{}, err
	}

	if err := provision(ctx, &tenant, dsn, in.Admin); err != nil {
		err = fmt.Errorf("provision tenant %s: %w", tenant.Code, err)
		err = errors.Join(err, model.Delete(platform, &tenant))
		// Only the file this call made; an operator's own database is theirs.
		if path, ok := sqlitePath(dsn); ok && in.DatabaseURL == "" {
			err = errors.Join(err, tenancy.PoolFrom(ctx).Close(dsn), removeSQLite(path))
		}
		return models.Tenant{}, err
	}
	return tenant, nil
}

// Migrate runs pending migrations on the tenant's database and adds the
// permissions of newly installed modules. It doesn't change the tenant's status.
func Migrate(ctx context.Context, tenant *models.Tenant) error {
	conn, err := tenancy.PoolFrom(ctx).OpenTenant(ctx, *tenant)
	if err != nil {
		return err
	}
	tenantCtx := conn.Context(ctx)
	if err := migrateDatabase(tenantCtx, conn); err != nil {
		return err
	}
	if err := stampIdentity(tenantCtx, *tenant); err != nil {
		return err
	}
	values := schemaValues(ctx)
	if err := model.Update(tenancy.Platform(ctx), tenant, values); err != nil {
		return err
	}
	version := values["schema_version"].(string)
	tenant.SchemaVersion = &version
	return nil
}

func SetStatus(ctx context.Context, tenant *models.Tenant, status string) error {
	if err := model.Update(tenancy.Platform(ctx), tenant, db.Values{"status": status}); err != nil {
		return err
	}
	forgetTenant(ctx, *tenant)
	return nil
}

// Profile is what operators edit on a tenant; its code stays fixed.
type Profile struct {
	Name    string
	Domains []string
	Notes   string
	Tags    []string
}

// UpdateProfile replaces the tenant's name, custom domains, notes and tags.
func UpdateProfile(ctx context.Context, tenant *models.Tenant, profile Profile) error {
	platform := tenancy.Platform(ctx)
	oldHosts, err := tenancy.Hosts(ctx, *tenant)
	if err != nil {
		return err
	}
	var notes *string
	if profile.Notes != "" {
		notes = &profile.Notes
	}
	err = db.Transaction(platform, func(tx context.Context) error {
		if err := model.Update(tx, tenant, db.Values{"name": profile.Name, "notes": notes}); err != nil {
			return err
		}
		tenant.Name, tenant.Notes = profile.Name, notes
		existing, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Get(tx)
		if err != nil {
			return err
		}
		byHost := make(map[string]models.TenantDomain, len(existing))
		for _, d := range existing {
			byHost[d.Host] = d
		}
		if _, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Delete(tx); err != nil {
			return err
		}
		now := date.Now(ctx).UTC()
		var domains []models.TenantDomain
		for i, host := range profile.Domains {
			domain := models.TenantDomain{
				TenantID:   tenant.ID,
				Host:       host,
				IsPrimary:  i == 0,
				Status:     models.DomainVerified,
				VerifiedAt: &now,
			}
			if prev, ok := byHost[host]; ok {
				domain.Purpose = prev.Purpose
				domain.Status = prev.Status
				domain.VerificationToken = prev.VerificationToken
				domain.VerifiedAt = prev.VerifiedAt
			}
			if err := model.Create(tx, &domain); err != nil {
				return err
			}
			domains = append(domains, domain)
		}
		tenant.Domains = domains

		if _, err := model.Query[models.TenantTag]().Where("tenant_id", "=", tenant.ID).Delete(tx); err != nil {
			return err
		}
		var tags []models.TenantTag
		for _, name := range profile.Tags {
			tag := models.TenantTag{TenantID: tenant.ID, Tag: name}
			if err := model.Create(tx, &tag); err != nil {
				return err
			}
			tags = append(tags, tag)
		}
		tenant.Tags = tags
		return nil
	})
	if err != nil {
		return err
	}
	hosts := append(append([]string{}, oldHosts...), profile.Domains...)
	if err := tenancy.ForgetHosts(ctx, hosts...); err != nil {
		slog.WarnContext(ctx, "Tenant cache couldn't be cleared.", "tenant", tenant.Code, "error", err)
	}
	return nil
}

// forgetTenant drops the tenant's cached host lookups. If the cache is down
// the change still stands, and other processes see it once the entry expires.
func forgetTenant(ctx context.Context, tenant models.Tenant) {
	if err := tenancy.Forget(ctx, tenant); err != nil {
		slog.WarnContext(ctx, "Tenant cache couldn't be cleared.", "tenant", tenant.Code, "error", err)
	}
}

// Delete removes the tenant's registration and, for SQLite, its database
// file. A Postgres database is left for the operator to drop, since the
// application's database user shouldn't be able to drop databases.
func Delete(ctx context.Context, tenant *models.Tenant) (string, error) {
	dsn := tenant.DatabaseURL.Value
	if err := tenancy.PoolFrom(ctx).Close(dsn); err != nil {
		return "", err
	}
	hosts, err := tenancy.Hosts(ctx, *tenant)
	if err != nil {
		return "", err
	}

	code, id := tenant.Code, tenant.ID
	err = db.Transaction(tenancy.Platform(ctx), func(ctx context.Context) error {
		if _, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Delete(ctx); err != nil {
			return err
		}
		if _, err := model.Query[models.TenantTag]().Where("tenant_id", "=", tenant.ID).Delete(ctx); err != nil {
			return err
		}
		return model.Delete(ctx, tenant)
	})
	if err != nil {
		return "", err
	}
	if err := tenancy.ForgetHosts(ctx, hosts...); err != nil {
		slog.WarnContext(ctx, "Tenant cache couldn't be cleared.", "tenant", code, "error", err)
	}
	tenancy.InvalidateTenantDisk(id)
	if err := RetireBackups(ctx, code, id); err != nil {
		slog.WarnContext(ctx, "Tenant backups couldn't be retired.", "tenant", code, "error", err)
	}

	events.Publish(ctx, events.TenantDeleted{TenantID: id})

	path, ok := sqlitePath(dsn)
	switch {
	case isMySQL(dsn):
		return "Registration removed. Drop the MySQL database yourself: " + tenancy.MaskURL(dsn), nil
	case !ok:
		return "Registration removed. Drop the Postgres database yourself: " + tenancy.MaskURL(dsn), nil
	}
	if err := removeSQLite(path); err != nil {
		return "", err
	}
	return "Registration and database file removed.", nil
}

func provision(ctx context.Context, tenant *models.Tenant, dsn string, admin actions.UserInput) error {
	conn, err := tenancy.PoolFrom(ctx).Open(dsn)
	if err != nil {
		return err
	}
	tenantCtx := conn.Context(ctx)
	if err := migrateDatabase(tenantCtx, conn); err != nil {
		return err
	}
	if err := stampIdentity(tenantCtx, *tenant); err != nil {
		return err
	}

	err = db.Transaction(tenantCtx, func(ctx context.Context) error {
		role, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).Where("slug", "=", models.AdminRole).First(ctx)
		if err != nil {
			return err
		}
		admin.RoleIDs = []int64{role.ID}
		_, err = actions.CreateUser(ctx, admin)
		return err
	})
	if err != nil {
		return err
	}

	values := schemaValues(ctx)
	values["status"] = models.TenantReady
	if err := model.Update(tenancy.Platform(ctx), tenant, values); err != nil {
		return err
	}
	version := values["schema_version"].(string)
	tenant.Status = models.TenantReady
	tenant.SchemaVersion = &version
	return nil
}

func migrateDatabase(ctx context.Context, conn *db.DB) error {
	if _, err := (db.Migrator{DB: conn, Migrations: migrations.Tenant()}).Migrate(ctx); err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := actions.SyncPermissions(ctx, module.Tenant); err != nil {
			return err
		}
		if cfg := config.From(ctx); cfg != nil && cfg.App.Env == config.Local {
			return payments.SeedDemo(ctx)
		}
		return nil
	})
}

// newSQLiteDatabase returns the URL of a new SQLite file for the tenant; a
// suffix tells restored copies apart from the original.
func newSQLiteDatabase(ctx context.Context, code, suffix string) (string, error) {
	dir := tenancy.StoragePath(ctx, "tenants")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := code
	if suffix != "" {
		name += "-" + suffix
	}
	return "sqlite:" + filepath.ToSlash(filepath.Join(dir, name+".sqlite")), nil
}

func sqlitePath(dsn string) (string, bool) {
	path, ok := strings.CutPrefix(dsn, "sqlite:")
	if !ok {
		return "", false
	}
	path, _, _ = strings.Cut(path, "?")
	return filepath.FromSlash(path), true
}

func removeSQLite(path string) error {
	var errs []error
	for _, file := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func driverOf(dsn string) string {
	switch {
	case strings.HasPrefix(dsn, "postgres://"):
		return "postgres"
	case isMySQL(dsn):
		return "mysql"
	}
	return "sqlite"
}

// isMySQL reports whether dsn names a MySQL or MariaDB database.
func isMySQL(dsn string) bool {
	return strings.HasPrefix(dsn, "mysql://") || strings.HasPrefix(dsn, "mariadb://")
}
