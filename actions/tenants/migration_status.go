package tenants

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/migrations"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
)

const (
	MigrationCurrent   = "current"
	MigrationPending   = "pending"
	MigrationMigrating = "migrating"
	MigrationFailed    = "failed"
)

// SchemaVersion is a short fingerprint of the tenant migration set in this build.
func SchemaVersion() string {
	list := migrations.Tenant()
	names := make([]string, len(list))
	for i, m := range list {
		names[i] = m.Name
	}
	sum := sha256.Sum256([]byte(strings.Join(names, "\n")))
	return hex.EncodeToString(sum[:8])
}

// MigrationStatus derives a tenant's schema state from its stored fingerprint
// and the latest migrate operation (without opening the tenant database).
func MigrationStatus(tenant models.Tenant, latestMigrate *models.TenantOperation) string {
	if latestMigrate != nil && latestMigrate.IsActive() {
		return MigrationMigrating
	}
	if latestMigrate != nil && latestMigrate.Status == models.OperationFailed {
		return MigrationFailed
	}
	if tenant.SchemaVersion == nil || *tenant.SchemaVersion != SchemaVersion() {
		return MigrationPending
	}
	return MigrationCurrent
}

// AttachMigrationStatuses fills MigrationStatus on each tenant using one query
// for their latest migrate operations.
func AttachMigrationStatuses(ctx context.Context, tenants []models.Tenant) error {
	if len(tenants) == 0 {
		return nil
	}
	ids := make([]int64, len(tenants))
	for i, tenant := range tenants {
		ids[i] = tenant.ID
	}
	ops, err := model.Query[models.TenantOperation]().
		WhereIn("tenant_id", ids).
		Where("kind", "=", models.OperationMigrate).
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return err
	}
	latest := map[int64]*models.TenantOperation{}
	for i := range ops {
		op := &ops[i]
		if _, ok := latest[op.TenantID]; ok {
			continue
		}
		latest[op.TenantID] = op
	}
	for i := range tenants {
		tenants[i].MigrationStatus = MigrationStatus(tenants[i], latest[tenants[i].ID])
	}
	return nil
}

// PendingMigrationNames lists registered tenant migrations that have not run
// on the tenant's database yet.
func PendingMigrationNames(ctx context.Context, tenant models.Tenant) ([]string, error) {
	conn, err := tenancy.PoolFrom(ctx).OpenTenant(ctx, tenant)
	if err != nil {
		return nil, err
	}
	statuses, err := (db.Migrator{DB: conn, Migrations: migrations.Tenant()}).Status(conn.Context(ctx))
	if err != nil {
		return nil, err
	}
	var pending []string
	for _, status := range statuses {
		if status.Registered && status.Batch == 0 {
			pending = append(pending, status.Name)
		}
	}
	return pending, nil
}

// FilterMigration restricts a tenant query to those whose derived migration
// status matches. current is SchemaVersion().
func FilterMigration(query *model.Builder[models.Tenant], status, current string) *model.Builder[models.Tenant] {
	activeMigrate := activeMigrateExists()
	failedMigrate := failedLatestMigrateExists()
	switch status {
	case MigrationMigrating:
		return query.WhereExists(activeMigrate)
	case MigrationFailed:
		return query.WhereExists(failedMigrate).WhereNotExists(activeMigrate)
	case MigrationPending:
		return query.
			WhereGroup(func(g *model.Builder[models.Tenant]) *model.Builder[models.Tenant] {
				return g.WhereNull("schema_version").OrWhere("schema_version", "!=", current)
			}).
			WhereNotExists(activeMigrate).
			WhereNotExists(failedMigrate)
	case MigrationCurrent:
		return query.
			Where("schema_version", "=", current).
			WhereNotExists(activeMigrate).
			WhereNotExists(failedMigrate)
	default:
		return query
	}
}

func activeMigrateExists() *db.Query {
	return db.Table("tenant_operations").
		SelectRaw("1").
		WhereRaw("tenant_operations.tenant_id = tenants.id").
		Where("kind", "=", models.OperationMigrate).
		WhereIn("status", []string{models.OperationQueued, models.OperationRunning})
}

func failedLatestMigrateExists() *db.Query {
	return db.Table("tenant_operations").
		SelectRaw("1").
		WhereRaw("tenant_operations.tenant_id = tenants.id").
		Where("kind", "=", models.OperationMigrate).
		Where("status", "=", models.OperationFailed).
		WhereRaw(`tenant_operations.id = (
			select max(id) from tenant_operations as latest
			where latest.tenant_id = tenants.id and latest.kind = ?
		)`, models.OperationMigrate)
}

func schemaValues(ctx context.Context) db.Values {
	version := SchemaVersion()
	return db.Values{
		"migrated_at":    date.Now(ctx),
		"schema_version": version,
	}
}

func clearSchemaVersion(ctx context.Context, tenant *models.Tenant) error {
	if err := model.Update(tenancy.Platform(ctx), tenant, db.Values{"schema_version": nil}); err != nil {
		return fmt.Errorf("clear schema version: %w", err)
	}
	tenant.SchemaVersion = nil
	return nil
}

// OperationView is a tenant operation with its message in the reader's
// language.
type OperationView struct {
	models.TenantOperation
	Message *string `json:"message"`
}

// ViewOperations renders ops' messages in ctx's language.
func ViewOperations(ctx context.Context, ops []models.TenantOperation) []OperationView {
	views := make([]OperationView, len(ops))
	for i, op := range ops {
		views[i] = ViewOperation(ctx, op)
	}
	return views
}

// ViewOperation renders op's message in ctx's language.
func ViewOperation(ctx context.Context, op models.TenantOperation) OperationView {
	view := OperationView{TenantOperation: op}
	if op.Message != nil {
		text := op.Message.In(i18n.LocaleOf(ctx))
		view.Message = &text
	}
	return view
}
