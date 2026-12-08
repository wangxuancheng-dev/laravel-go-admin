package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/model"

	"app/actions/tenants"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
)

// MigrateTenants runs pending migrations on every provisioned tenant, such as
// after a deploy. Run `laravel migrate` first for the platform database. Each
// tenant is migrated as a tenant operation, so it never runs alongside a
// backup, restore or another migration of the same tenant. --queue hands the
// tenants to the queue workers to migrate in parallel. --pending limits the
// run to tenants whose schema is behind or whose latest migrate failed.
type MigrateTenants struct {
	queue   bool
	pending bool
}

func (*MigrateTenants) Name() string        { return "tenants:migrate" }
func (*MigrateTenants) Description() string { return "Run pending migrations on every tenant database" }

func (m *MigrateTenants) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&m.queue, "queue", false, "Queue one migration per tenant instead of running them here")
	flags.BoolVar(&m.pending, "pending", false, "Only tenants whose schema is behind or whose latest migrate failed")
}

func (m *MigrateTenants) Run(ctx context.Context, c *console.Console) error {
	if !tenancy.Enabled(ctx) {
		c.Info("Tenancy is off: `laravel migrate` covers the only database.")
		return nil
	}

	if m.queue {
		queued, busy, err := jobs.QueueTenantMigrations(ctx, nil, nil, m.pending)
		if err != nil {
			return err
		}
		c.Line(fmt.Sprintf("queued=%d busy=%d", queued, busy))
		return nil
	}

	var errs []error
	err := jobs.EachMigratableTenant(ctx, m.pending, func(tenant models.Tenant) error {
		if err := m.migrateNow(ctx, tenant); err != nil {
			c.Error(fmt.Sprintf("%s: %v", tenant.Code, err))
			errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
			return nil
		}
		c.Line(tenant.Code + ": migrated")
		return nil
	})
	if err != nil {
		return err
	}
	return errors.Join(errs...)
}

func (m *MigrateTenants) migrateNow(ctx context.Context, tenant models.Tenant) error {
	op, err := jobs.RunTenantOperationNow(ctx, tenant, models.OperationMigrate, nil)
	if err != nil {
		return err
	}
	if op.Status == models.OperationFailed && op.Message != nil {
		return errors.New(*op.Message)
	}
	return nil
}

// TenantStatus lists each ready/suspended tenant's derived migration status.
type TenantStatus struct{}

func (*TenantStatus) Name() string        { return "tenants:status" }
func (*TenantStatus) Description() string { return "List each tenant's schema migration status" }

func (*TenantStatus) Run(ctx context.Context, c *console.Console) error {
	if !tenancy.Enabled(ctx) {
		c.Info("Tenancy is off: there is only the default database.")
		return nil
	}

	query := model.Query[models.Tenant]().
		WhereIn("status", []string{models.TenantReady, models.TenantSuspended}).
		OrderBy("id")
	rows := [][]string{}
	for batch, err := range query.ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		if err := tenants.AttachMigrationStatuses(ctx, batch); err != nil {
			return err
		}
		for _, tenant := range batch {
			version := ""
			if tenant.SchemaVersion != nil {
				version = *tenant.SchemaVersion
			}
			migrated := ""
			if tenant.MigratedAt != nil {
				migrated = tenant.MigratedAt.UTC().Format(time.RFC3339)
			}
			rows = append(rows, []string{
				tenant.Code, tenant.Status, tenant.MigrationStatus, version, migrated,
			})
		}
	}
	if len(rows) == 0 {
		c.Info("No ready or suspended tenants.")
		return nil
	}
	c.Table([]string{"Code", "Status", "Migration", "Schema", "Migrated"}, rows)
	return nil
}
