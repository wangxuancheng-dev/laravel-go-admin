package commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	laravel "go.laravel.com"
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

const (
	// TaskScopePlatform is work on the platform database or shared storage.
	TaskScopePlatform = "platform"
	// TaskScopeTenants is work that fans out to ready tenant workspaces.
	TaskScopeTenants = "tenants"
)

// TaskDef is a scheduled task the platform console lists and can run by hand.
type TaskDef struct {
	Name string
	// Expression describes the frequency for operators, such as "Daily at 03:00".
	Expression string
	// Description is a short operator-facing summary of what the task does.
	Description string
	// Scope is TaskScopePlatform or TaskScopeTenants for the console grouping.
	Scope string
	Run   func(context.Context) error

	every func(*schedule.Task) *schedule.Task
}

// Tasks lists the scheduled tasks in the order they are registered.
func Tasks() []TaskDef {
	return []TaskDef{
		{Name: "prune-orphan-tenant-databases", Expression: "Daily", Scope: TaskScopePlatform, Description: "Removes SQLite tenant database files that no tenant record uses anymore.", Run: pruneOrphanTenantDatabases, every: (*schedule.Task).Daily},
		{Name: "roll-up-tenant-usage", Expression: "Hourly", Scope: TaskScopePlatform, Description: "Copies each ready tenant's daily API counters into the platform usage table.", Run: rollUpTenantUsage, every: (*schedule.Task).Hourly},
		{Name: "tenant-schedule-ping", Expression: "Every five minutes", Scope: TaskScopeTenants, Description: "Writes one lightweight ping line per ready tenant so operators can verify per-tenant run history.", Run: tenantSchedulePing, every: (*schedule.Task).EveryFiveMinutes},
		{Name: "prune-operation-logs", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes old operation logs on the platform and queues the same prune for each tenant.", Run: pruneOperationLogs, every: (*schedule.Task).Daily},
		{Name: "prune-security-logs", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes old security logs on the platform and queues the same prune for each tenant.", Run: pruneSecurityLogs, every: (*schedule.Task).Daily},
		{Name: "backup-tenants", Expression: "Daily at 03:00", Scope: TaskScopeTenants, Description: "Queues a database backup for every ready tenant when daily backups are enabled.", Run: BackupTenants, every: dailyAt("03:00")},
		{Name: "prune-abandoned-media-chunks", Expression: "Hourly", Scope: TaskScopeTenants, Description: "Deletes incomplete media upload chunks left behind by abandoned uploads.", Run: pruneAbandonedMediaChunks, every: (*schedule.Task).Hourly},
		{Name: "purge-media-trash", Expression: "Daily", Scope: TaskScopeTenants, Description: "Permanently deletes media that has stayed in the trash past retention.", Run: purgeMediaTrash, every: (*schedule.Task).Daily},
		{Name: "prune-orphan-media", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes stored media objects that no file or size variant row points to.", Run: pruneOrphanMedia, every: (*schedule.Task).Daily},
		{Name: "remind-ending-plans", Expression: "Daily at 09:00", Scope: TaskScopeTenants, Description: "Notifies operators and billing managers when a plan or trial ends in 7 days or 1 day.", Run: RemindEndingPlans, every: dailyAt("09:00")},
		{Name: "verify-pending-domains", Expression: "Every five minutes", Scope: TaskScopePlatform, Description: "Checks DNS TXT and CNAME records for pending custom domains and activates verified ones.", Run: verifyPendingDomains, every: (*schedule.Task).EveryFiveMinutes},
	}
}

// TaskByName finds a scheduled task by its name.
func TaskByName(name string) (TaskDef, bool) {
	for _, task := range Tasks() {
		if task.Name == name {
			return task, true
		}
	}
	return TaskDef{}, false
}

// RunTask executes a scheduled task and stores its result, including any
// lines the task wrote with actions.WriteRunOutput and per-tenant notes.
func RunTask(ctx context.Context, def TaskDef, trigger string, operator *models.User) error {
	ctx = actions.WithRunOutput(ctx)
	started := date.Now(ctx)
	runErr := def.Run(ctx)
	if err := actions.RecordScheduledTaskRun(ctx, def.Name, started, date.Now(ctx), runErr, trigger, operator, actions.ScheduledTaskRunKeep(def.Expression), actions.RunOutput(ctx)); err != nil {
		laravel.Report(ctx, err)
	}
	return runErr
}

func Schedule(ctx context.Context, s *schedule.Schedule) {
	for _, task := range Tasks() {
		def := task
		// OnOneRunner: with schedule:work on several servers, each task still
		// runs once (the lock lives in the shared cache).
		def.every(s.Call(def.Name, func(ctx context.Context) error {
			return RunTask(ctx, def, models.TaskTriggerCron, nil)
		})).OnOneRunner()
	}
}

func dailyAt(at string) func(*schedule.Task) *schedule.Task {
	return func(task *schedule.Task) *schedule.Task { return task.DailyAt(at) }
}

// tenantSchedulePing notes one cheap line per ready tenant for schedule history tests.
func tenantSchedulePing(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		actions.WriteRunOutput(ctx, "tenancy off; ping skipped")
		return nil
	}
	n := 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		tenant := *tenancy.From(ctx).Tenant
		msg := "ping ok at " + started.UTC().Format(time.RFC3339)
		actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, msg)
		n++
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, "pinged %d tenants", n)
	return nil
}

// pruneOperationLogs prunes the default database's logs here and queues one
// job per tenant, each bound to its tenant's database.
func pruneOperationLogs(ctx context.Context) error {
	days := logretention.Load(ctx).OperationDays
	if tenancy.Enabled(ctx) {
		n, err := oplog.Prune(ctx, time.Duration(days)*24*time.Hour)
		if err != nil {
			return err
		}
		actions.WriteRunOutput(ctx, "platform: pruned %d operation logs (keep %d days)", n, days)
	}
	queued := 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		tenant := *tenancy.From(ctx).Tenant
		days := logretention.Load(ctx).OperationDays
		_, err := queue.Dispatch(ctx, jobs.PruneOperationLogs{Days: days})
		actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), err, fmt.Sprintf("queued prune-operation-logs (keep %d days)", days))
		if err != nil {
			return err
		}
		queued++
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, "queued prune-operation-logs for %d tenants", queued)
	return nil
}

func pruneSecurityLogs(ctx context.Context) error {
	days := logretention.Load(ctx).SecurityDays
	if tenancy.Enabled(ctx) {
		n, err := seclog.Prune(ctx, time.Duration(days)*24*time.Hour)
		if err != nil {
			return err
		}
		actions.WriteRunOutput(ctx, "platform: pruned %d security logs (keep %d days)", n, days)
	}
	queued := 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		tenant := *tenancy.From(ctx).Tenant
		days := logretention.Load(ctx).SecurityDays
		_, err := queue.Dispatch(ctx, jobs.PruneSecurityLogs{Days: days})
		actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), err, fmt.Sprintf("queued prune-security-logs (keep %d days)", days))
		if err != nil {
			return err
		}
		queued++
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, "queued prune-security-logs for %d tenants", queued)
	return nil
}

func pruneOrphanTenantDatabases(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		actions.WriteRunOutput(ctx, "tenancy off; nothing to prune")
		return nil
	}
	n, err := tenants.PruneOrphanDatabases(ctx)
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, "deleted %d orphan tenant database files", n)
	return nil
}

func verifyPendingDomains(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		actions.WriteRunOutput(ctx, "tenancy off; nothing to verify")
		return nil
	}
	verified, pending, err := tenants.VerifyPendingDomains(ctx)
	actions.WriteRunOutput(ctx, "verified %d custom domains, %d still pending", verified, pending)
	return err
}

func pruneAbandonedMediaChunks(ctx context.Context) error {
	return eachMediaLibrary(ctx, "abandoned media chunks", media.PruneAbandonedChunks)
}

func purgeMediaTrash(ctx context.Context) error {
	return eachMediaLibrary(ctx, "trashed media", media.PurgeTrash)
}

func pruneOrphanMedia(ctx context.Context) error {
	return eachMediaLibrary(ctx, "orphan media objects", media.PruneOrphanObjects)
}

func rollUpTenantUsage(ctx context.Context) error {
	if err := metering.RollUp(ctx); err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, "rolled up tenant API usage")
	return nil
}

// eachMediaLibrary runs task on the app's own media library, or with tenancy
// on, on every tenant's.
func eachMediaLibrary(ctx context.Context, label string, task func(context.Context) (int, error)) error {
	if !tenancy.Enabled(ctx) {
		n, err := task(ctx)
		if err != nil {
			return err
		}
		actions.WriteRunOutput(ctx, "removed %d %s", n, label)
		return nil
	}
	total, count := 0, 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		tenant := *tenancy.From(ctx).Tenant
		n, err := task(ctx)
		actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), err, fmt.Sprintf("removed %d %s", n, label))
		if err != nil {
			return err
		}
		count++
		total += n
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, "removed %d %s across %d tenants", total, label, count)
	return nil
}

// BackupTenants queues a backup of every ready tenant when TENANT_BACKUP_DAILY
// is on, whatever its plan: these are the platform's disaster recovery. A
// tenant busy with another operation is skipped until the next run.
func BackupTenants(ctx context.Context) error {
	if !tenancy.Enabled(ctx) || !tenancy.ConfigFrom(ctx).BackupDaily {
		actions.WriteRunOutput(ctx, "daily tenant backups off; nothing queued")
		return nil
	}
	ready, err := model.Query[models.Tenant]().Where("status", "=", models.TenantReady).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	var errs []error
	queued, skipped := 0, 0
	for _, tenant := range ready {
		started := date.Now(ctx)
		_, err := jobs.StartTenantOperation(ctx, tenant, models.OperationBackup, "", nil)
		switch {
		case errors.Is(err, jobs.ErrTenantBusy):
			skipped++
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, "skipped: tenant busy")
		case err != nil:
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), err, "")
			errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
		default:
			queued++
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, "queued backup")
		}
	}
	actions.WriteRunOutput(ctx, "queued %d backups, skipped busy %d", queued, skipped)
	return errors.Join(errs...)
}

// RemindEndingPlans warns before a paid plan or trial drops to free: a week
// ahead and again on the last day. Each run looks at a one-day slice of each
// window, so a daily run reminds every tenant exactly twice without keeping
// track of who was told. Operators who manage tenants hear about every
// tenant; each ready tenant's billing managers hear about their own.
func RemindEndingPlans(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		actions.WriteRunOutput(ctx, "tenancy off; nothing to remind")
		return nil
	}
	platform := tenancy.Platform(ctx)
	now := date.Now(ctx).UTC().Truncate(time.Hour)
	var errs []error
	reminded := 0
	for _, days := range []int{7, 1} {
		to := now.AddDate(0, 0, days)
		ending, err := tenants.EndingBetween(model.Query[models.Tenant](), to.AddDate(0, 0, -1), to).OrderBy("id").Get(platform)
		if err != nil {
			return err
		}
		for _, tenant := range ending {
			started := date.Now(ctx)
			err := remindEndingPlan(ctx, tenant)
			if err != nil {
				actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), err, fmt.Sprintf("%dd window", days))
				errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
				continue
			}
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, fmt.Sprintf("reminded (%dd window)", days))
			reminded++
		}
	}
	actions.WriteRunOutput(ctx, "sent plan-ending reminders for %d tenants", reminded)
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
