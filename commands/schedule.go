package commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"app/actions"
	"app/actions/tenants"
	"app/internal/logretention"
	"app/internal/metering"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/modules/media"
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
	s.Call("prune-abandoned-media-chunks", pruneAbandonedMediaChunks).Hourly().OnOneRunner()
	s.Call("purge-media-trash", purgeMediaTrash).Daily().OnOneRunner()
	s.Call("prune-orphan-media", pruneOrphanMedia).Daily().OnOneRunner()
	s.Call("roll-up-tenant-usage", metering.RollUp).Hourly().OnOneRunner()
	s.Call("remind-ending-plans", RemindEndingPlans).DailyAt("09:00").OnOneRunner()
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

func pruneAbandonedMediaChunks(ctx context.Context) error {
	return eachMediaLibrary(ctx, media.PruneAbandonedChunks)
}

func purgeMediaTrash(ctx context.Context) error {
	return eachMediaLibrary(ctx, media.PurgeTrash)
}

func pruneOrphanMedia(ctx context.Context) error {
	return eachMediaLibrary(ctx, media.PruneOrphanObjects)
}

// eachMediaLibrary runs task on the app's own media library, or with tenancy
// on, on every tenant's.
func eachMediaLibrary(ctx context.Context, task func(context.Context) (int, error)) error {
	if !tenancy.Enabled(ctx) {
		_, err := task(ctx)
		return err
	}
	return tenancy.EachTenant(ctx, func(ctx context.Context) error {
		_, err := task(ctx)
		return err
	})
}

// BackupTenants queues a backup of every ready tenant when TENANT_BACKUP_DAILY
// is on, whatever its plan: these are the platform's disaster recovery. A
// tenant busy with another operation is skipped until the next run.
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
		_, err := jobs.StartTenantOperation(ctx, tenant, models.OperationBackup, "", nil)
		if err != nil && !errors.Is(err, jobs.ErrTenantBusy) {
			errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
		}
	}
	return errors.Join(errs...)
}

// RemindEndingPlans warns before a paid plan or trial drops to free: a week
// ahead and again on the last day. Each run looks at a one-day slice of each
// window, so a daily run reminds every tenant exactly twice without keeping
// track of who was told. Operators who manage tenants hear about every
// tenant; each ready tenant's billing managers hear about their own.
func RemindEndingPlans(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		return nil
	}
	platform := tenancy.Platform(ctx)
	now := date.Now(ctx).UTC().Truncate(time.Hour)
	var errs []error
	for _, days := range []int{7, 1} {
		to := now.AddDate(0, 0, days)
		ending, err := tenants.EndingBetween(model.Query[models.Tenant](), to.AddDate(0, 0, -1), to).OrderBy("id").Get(platform)
		if err != nil {
			return err
		}
		for _, tenant := range ending {
			if err := remindEndingPlan(ctx, tenant); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
			}
		}
	}
	return errors.Join(errs...)
}

func remindEndingPlan(ctx context.Context, tenant models.Tenant) error {
	what := "plan"
	if tenant.PlanExpiresAt == nil {
		what = "trial"
	}
	at := tenant.Deadline().UTC().Format("2006-01-02 15:04") + " UTC"
	title := "Plan ending soon"

	body := fmt.Sprintf("The %s %s of %s (%s) ends on %s.", tenant.Plan, what, tenant.Name, tenant.Code, at)
	err := actions.NotifyUsersWith(tenancy.Platform(ctx), "platform.tenants.manage", models.NotifyPlanEnding, title, body)
	actions.NotifyOperatorsGroup(ctx, models.NotifyPlanEnding, title, body)
	if tenant.Status != models.TenantReady {
		return err
	}

	tenantCtx, enterErr := tenancy.Enter(ctx, tenant)
	if enterErr != nil {
		return errors.Join(err, enterErr)
	}
	body = fmt.Sprintf("Your %s %s ends on %s. Renew to keep its features.", tenant.Plan, what, at)
	err = errors.Join(err, actions.NotifyUsersWith(tenantCtx, "billing.manage", models.NotifyPlanEnding, title, body))
	actions.NotifyWorkspaceGroup(tenantCtx, models.NotifyPlanEnding, title, body)
	return err
}
