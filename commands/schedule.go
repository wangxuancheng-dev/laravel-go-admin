package commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"app/actions/tenants"
	"app/internal/features"
	"app/internal/logretention"
	"app/internal/metering"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/oplog"
	"app/seclog"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	// OnOneRunner: with schedule:work on several servers, each task still
	// runs once (the lock lives in the shared cache).
	s.Call("prune-operation-logs", pruneOperationLogs).Daily().OnOneRunner()
	s.Call("prune-security-logs", pruneSecurityLogs).Daily().OnOneRunner()
	s.Call("backup-tenants", BackupTenants).DailyAt("03:00").OnOneRunner()
	s.Call("prune-orphan-tenant-databases", pruneOrphanTenantDatabases).Daily().OnOneRunner()
	s.Call("roll-up-tenant-usage", metering.RollUp).Hourly().OnOneRunner()
}

// pruneOperationLogs prunes the default database's logs here and queues one
// job per tenant, each bound to its tenant's database.
func pruneOperationLogs(ctx context.Context) error {
	days := logretention.Load(ctx).OperationDays
	if tenancy.Enabled(ctx) {
		if _, err := oplog.Prune(ctx, time.Duration(days)*24*time.Hour); err != nil {
			return err
		}
	}
	return tenancy.EachTenant(ctx, func(ctx context.Context) error {
		days := logretention.Load(ctx).OperationDays
		_, err := queue.Dispatch(ctx, jobs.PruneOperationLogs{Days: days})
		return err
	})
}

func pruneSecurityLogs(ctx context.Context) error {
	days := logretention.Load(ctx).SecurityDays
	if tenancy.Enabled(ctx) {
		if _, err := seclog.Prune(ctx, time.Duration(days)*24*time.Hour); err != nil {
			return err
		}
	}
	return tenancy.EachTenant(ctx, func(ctx context.Context) error {
		days := logretention.Load(ctx).SecurityDays
		_, err := queue.Dispatch(ctx, jobs.PruneSecurityLogs{Days: days})
		return err
	})
}

func pruneOrphanTenantDatabases(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		return nil
	}
	_, err := tenants.PruneOrphanDatabases(ctx)
	return err
}

// BackupTenants queues a backup of every ready tenant when TENANT_BACKUP_DAILY
// is on. A tenant busy with another operation is skipped until the next run.
func BackupTenants(ctx context.Context) error {
	if !tenancy.Enabled(ctx) || !tenancy.ConfigFrom(ctx).BackupDaily {
		return nil
	}
	ready, err := model.Query[models.Tenant]().Where("status", "=", models.TenantReady).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	var errs []error
	for _, tenant := range ready {
		if !features.TenantHas(ctx, &tenant, "backups") {
			continue
		}
		_, err := jobs.StartTenantOperation(ctx, tenant, models.OperationBackup, "", nil)
		if err != nil && !errors.Is(err, jobs.ErrTenantBusy) {
			errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
		}
	}
	return errors.Join(errs...)
}
