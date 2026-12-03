package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"go.laravel.com/console"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/jobs"
	"app/models"
)

// MigrateTenants runs pending migrations on every provisioned tenant, such as
// after a deploy. Run `laravel migrate` first for the platform database. Each
// tenant is migrated as a tenant operation, so it never runs alongside a
// backup, restore or another migration of the same tenant. --queue hands the
// tenants to the queue workers to migrate in parallel.
type MigrateTenants struct {
	queue bool
}

func (*MigrateTenants) Name() string        { return "tenants:migrate" }
func (*MigrateTenants) Description() string { return "Run pending migrations on every tenant database" }

func (m *MigrateTenants) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&m.queue, "queue", false, "Queue one migration per tenant instead of running them here")
}

func (m *MigrateTenants) Run(ctx context.Context, c *console.Console) error {
	if !tenancy.Enabled(ctx) {
		c.Info("Tenancy is off: `laravel migrate` covers the only database.")
		return nil
	}

	tenants, err := model.Query[models.Tenant]().
		WhereIn("status", []string{models.TenantReady, models.TenantSuspended}).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}

	var errs []error
	for _, tenant := range tenants {
		if err := m.migrate(ctx, tenant); err != nil {
			c.Error(fmt.Sprintf("%s: %v", tenant.Code, err))
			errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
			continue
		}
		if m.queue {
			c.Line(tenant.Code + ": queued")
		} else {
			c.Line(tenant.Code + ": migrated")
		}
	}
	return errors.Join(errs...)
}

func (m *MigrateTenants) migrate(ctx context.Context, tenant models.Tenant) error {
	if m.queue {
		_, err := jobs.StartTenantOperation(ctx, tenant, models.OperationMigrate, "", nil)
		return err
	}
	op, err := jobs.RunTenantOperationNow(ctx, tenant, models.OperationMigrate, nil)
	if err != nil {
		return err
	}
	if op.Status == models.OperationFailed && op.Message != nil {
		return errors.New(*op.Message)
	}
	return nil
}
