package commands

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/schedule"

	"app/actions"
	"app/actions/servers"
	"app/actions/tenants"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/logretention"
	"app/internal/metering"
	"app/internal/module"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/oplog"
	"app/seclog"
)

const (
	// TaskScopePlatform is work on the platform database or shared storage.
	TaskScopePlatform = module.TaskScopePlatform
	// TaskScopeTenants is work that fans out to ready tenant workspaces.
	TaskScopeTenants = module.TaskScopeTenants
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

// Tasks lists the scheduled tasks in the order they are registered: app-owned
// first, then each module's Module.Schedule entries, then Module.TenantSchedules
// (each expanded to a sharded enqueue).
func Tasks() []TaskDef {
	tasks := []TaskDef{
		{Name: "prune-orphan-tenant-databases", Expression: "Daily", Scope: TaskScopePlatform, Description: "Removes SQLite tenant database files that no tenant record uses anymore.", Run: pruneOrphanTenantDatabases, every: (*schedule.Task).Daily},
		{Name: "roll-up-tenant-usage", Expression: "Hourly", Scope: TaskScopePlatform, Description: "Copies each ready tenant's daily API counters into the platform usage table.", Run: rollUpTenantUsage, every: (*schedule.Task).Hourly},
		{Name: "tenant-schedule-ping", Expression: "Every five minutes", Scope: TaskScopeTenants, Description: "Writes one lightweight ping line per ready tenant so operators can verify per-tenant run history.", Run: tenantSchedulePing, every: (*schedule.Task).EveryFiveMinutes},
		{Name: "prune-operation-logs", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes old operation logs on the platform and queues the same prune for each tenant.", Run: pruneOperationLogs, every: (*schedule.Task).Daily},
		{Name: "prune-security-logs", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes old security logs on the platform and queues the same prune for each tenant.", Run: pruneSecurityLogs, every: (*schedule.Task).Daily},
		{Name: "prune-user-sessions", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes signed-in browser records older than the maximum session age, on the platform and in each tenant.", Run: pruneUserSessions, every: (*schedule.Task).Daily},
		{Name: "prune-notifications", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes notifications read over 90 days ago, and any over a year old, on the platform and in each tenant.", Run: pruneNotifications, every: (*schedule.Task).Daily},
		{Name: "prune-webhook-deliveries", Expression: "Daily", Scope: TaskScopeTenants, Description: "Deletes webhook delivery records over 30 days old, on the platform and in each tenant.", Run: pruneWebhookDeliveries, every: (*schedule.Task).Daily},
		{Name: "backup-tenants", Expression: "Daily at 03:00", Scope: TaskScopeTenants, Description: "Queues a database backup for every ready tenant when daily backups are enabled.", Run: BackupTenants, every: dailyAt("03:00")},
		{Name: "verify-pending-domains", Expression: "Every five minutes", Scope: TaskScopePlatform, Description: "Checks DNS TXT and CNAME records for pending custom domains and activates verified ones.", Run: verifyPendingDomains, every: (*schedule.Task).EveryFiveMinutes},
	}
	for _, t := range module.Schedule() {
		tasks = append(tasks, TaskDef{
			Name: t.Name, Expression: t.Expression, Description: t.Description,
			Scope: t.Scope, Run: t.Run, every: t.Every,
		})
	}
	for _, t := range module.TenantSchedules() {
		name := t.Name
		tasks = append(tasks, TaskDef{
			Name: name, Expression: t.Expression, Description: t.Description,
			Scope: TaskScopeTenants, every: t.Every,
			Run: func(ctx context.Context) error {
				return jobs.EnqueueTenantSchedule(ctx, name)
			},
		})
	}
	return tasks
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
	// Not in Tasks: every scheduler reports itself, and a run a minute isn't
	// worth keeping in the run history.
	s.Call("server-report", servers.ReportScheduler).EveryMinute()
	for _, task := range Tasks() {
		def := task
		if def.every == nil {
			panic("commands: scheduled task " + def.Name + " is missing Every")
		}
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
		actions.WriteRunOutput(ctx, i18n.Key("Tenancy is off; nothing to do."))
		return nil
	}
	n := 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		tenant := *tenancy.From(ctx).Tenant
		at := started.UTC().Format(time.RFC3339)
		actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, i18n.Key("Ping OK at :at.", "at", at))
		n++
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, i18n.Key("Pinged :n tenants.", "n", strconv.Itoa(n)))
	return nil
}

// noteTenantResult notes the bound tenant's result in the task's run; with
// tenancy off there is none and the run itself is the record.
func noteTenantResult(ctx context.Context, started time.Time, runErr error, output i18n.Text) {
	if tenant := tenancy.From(ctx).Tenant; tenant != nil {
		actions.NoteTenantTaskResult(ctx, *tenant, started, date.Now(ctx), runErr, output)
	}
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
		actions.WriteRunOutput(ctx, onPlatform(pruned(n, days, "operation logs")))
	}
	queued := 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		days := logretention.Load(ctx).OperationDays
		_, err := tenancy.Dispatch(ctx, jobs.PruneOperationLogs{Days: days})
		noteTenantResult(ctx, started, err, i18n.Key("Prune queued (keeping :days days).", "days", strconv.Itoa(days)))
		if err != nil {
			return err
		}
		queued++
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, i18n.Key("Queued a prune for :n tenants.", "n", strconv.Itoa(queued)))
	return nil
}

func pruneSecurityLogs(ctx context.Context) error {
	days := logretention.Load(ctx).SecurityDays
	if tenancy.Enabled(ctx) {
		n, err := seclog.Prune(ctx, time.Duration(days)*24*time.Hour)
		if err != nil {
			return err
		}
		actions.WriteRunOutput(ctx, onPlatform(pruned(n, days, "security logs")))
	}
	queued := 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		days := logretention.Load(ctx).SecurityDays
		_, err := tenancy.Dispatch(ctx, jobs.PruneSecurityLogs{Days: days})
		noteTenantResult(ctx, started, err, i18n.Key("Prune queued (keeping :days days).", "days", strconv.Itoa(days)))
		if err != nil {
			return err
		}
		queued++
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, i18n.Key("Queued a prune for :n tenants.", "n", strconv.Itoa(queued)))
	return nil
}

func pruneNotifications(ctx context.Context) error {
	return pruneEverywhere(ctx, actions.PruneNotifications, "Pruned :n notifications.", jobs.PruneNotifications{})
}

func pruneWebhookDeliveries(ctx context.Context) error {
	return pruneEverywhere(ctx, actions.PruneWebhookDeliveries, "Pruned :n webhook deliveries.", jobs.PruneWebhookDeliveries{})
}

// pruneEverywhere runs prune on the default database here, reporting it with
// done (English with :n), and queues job to do the same in each tenant.
func pruneEverywhere(ctx context.Context, prune func(context.Context) (int64, error), done string, job any) error {
	if tenancy.Enabled(ctx) {
		n, err := prune(ctx)
		if err != nil {
			return err
		}
		actions.WriteRunOutput(ctx, onPlatform(i18n.Key(done, "n", strconv.FormatInt(n, 10))))
	}
	queued := 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		_, err := tenancy.Dispatch(ctx, job)
		noteTenantResult(ctx, started, err, i18n.Key("Prune queued."))
		if err != nil {
			return err
		}
		queued++
		return nil
	})
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, i18n.Key("Queued a prune for :n tenants.", "n", strconv.Itoa(queued)))
	return nil
}

// pruned is the run line for n rows of what (English to translate) deleted, keeping
// days of them.
func pruned(n int64, days int, what string) i18n.Text {
	return i18n.Key("Pruned :n :what (keeping :days days).", "n", strconv.FormatInt(n, 10), "days", strconv.Itoa(days)).With("what", i18n.Key(what))
}

// pruneUserSessions drops the signed-in browser rows of sign-ins past the
// console's maximum session age; those browsers are signed out by then.
func pruneUserSessions(ctx context.Context) error {
	if tenancy.Enabled(ctx) {
		n, err := actions.PruneDevices(ctx)
		if err != nil {
			return err
		}
		actions.WriteRunOutput(ctx, onPlatform(prunedSessions(ctx, n)))
	}
	return tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		n, err := actions.PruneDevices(ctx)
		if tenant := tenancy.From(ctx).Tenant; tenant != nil {
			actions.NoteTenantTaskResult(ctx, *tenant, started, date.Now(ctx), err, prunedSessions(ctx, n))
		} else if err == nil {
			actions.WriteRunOutput(ctx, prunedSessions(ctx, n))
		}
		return err
	})
}

func prunedSessions(ctx context.Context, n int64) i18n.Text {
	return pruned(n, int(loginsec.SessionMaxAge(ctx)/(24*time.Hour)), "signed-in browser records")
}

// onPlatform marks a run line as the platform database's, beside the
// tenants' own.
func onPlatform(line i18n.Text) i18n.Text {
	return i18n.Key("Platform: :line").With("line", line)
}

func pruneOrphanTenantDatabases(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		actions.WriteRunOutput(ctx, i18n.Key("Tenancy is off; nothing to do."))
		return nil
	}
	n, err := tenants.PruneOrphanDatabases(ctx)
	if err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, i18n.Key("Deleted :n orphan tenant database files.", "n", strconv.Itoa(n)))
	return nil
}

func verifyPendingDomains(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		actions.WriteRunOutput(ctx, i18n.Key("Tenancy is off; nothing to do."))
		return nil
	}
	verified, pending, err := tenants.VerifyPendingDomains(ctx)
	actions.WriteRunOutput(ctx, i18n.Key("Verified :verified custom domains, :pending still pending.", "verified", strconv.Itoa(verified), "pending", strconv.Itoa(pending)))
	return err
}

func rollUpTenantUsage(ctx context.Context) error {
	if err := metering.RollUp(ctx); err != nil {
		return err
	}
	actions.WriteRunOutput(ctx, i18n.Key("Rolled up tenant API usage."))
	return nil
}

// BackupTenants queues a backup of every ready tenant when TENANT_BACKUP_DAILY
// is on, whatever its plan: these are the platform's disaster recovery. A
// tenant busy with another operation is skipped until the next run.
func BackupTenants(ctx context.Context) error {
	if !tenancy.Enabled(ctx) || !tenancy.ConfigFrom(ctx).BackupDaily {
		actions.WriteRunOutput(ctx, i18n.Key("Daily tenant backups are off; nothing queued."))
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
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, i18n.Key("Skipped: the tenant is busy."))
		case err != nil:
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), err, i18n.Text{})
			errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
		default:
			queued++
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, i18n.Key("Backup queued."))
		}
	}
	actions.WriteRunOutput(ctx, i18n.Key("Queued :queued backups, skipped :skipped busy tenants.", "queued", strconv.Itoa(queued), "skipped", strconv.Itoa(skipped)))
	return errors.Join(errs...)
}
