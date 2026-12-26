package payments

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/schedule"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/taskrun"
	"app/internal/tenancy"
)

func scheduledTasks() []module.ScheduledTask {
	return []module.ScheduledTask{
		{
			Name: "reconcile-pending-payments", Expression: "Every five minutes", Scope: module.TaskScopeTenants,
			Description: "Asks each channel about collects, payouts and refunds still pending after 10 minutes and applies the answers, then retries what settled ones still owe the wallet, orders and plans.",
			Run:         scheduleReconcilePending, Every: (*schedule.Task).EveryFiveMinutes,
		},
	}
}

func scheduleReconcilePending(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		res, err := reconcileAll(ctx)
		if err != nil {
			return err
		}
		taskrun.Write(ctx, reconciled(res))
		return nil
	}

	total := ReconcileResult{}
	scopes := 0
	note := func(ctx context.Context) error {
		started := date.Now(ctx)
		res, err := reconcileAll(ctx)
		out := reconciled(res)
		if tenant := tenancy.From(ctx).Tenant; tenant != nil {
			taskrun.NoteTenant(ctx, *tenant, started, date.Now(ctx), err, out)
		} else {
			taskrun.Write(ctx, i18n.Key("Platform: :line").With("line", out))
		}
		if err != nil {
			return err
		}
		total.Checked += res.Checked
		total.Updated += res.Updated
		total.Failed += res.Failed
		scopes++
		return nil
	}

	if err := note(tenancy.Platform(ctx)); err != nil {
		return err
	}
	if err := tenancy.EachTenant(ctx, note); err != nil {
		return err
	}
	taskrun.Write(ctx, i18n.Key("Across :databases databases: :line", "databases", strconv.Itoa(scopes)).With("line", reconciled(total)))
	return nil
}

// reconcileAll asks about the bound database's collects, payouts and refunds,
// and finishes the work settled ones still owe.
func reconcileAll(ctx context.Context) (ReconcileResult, error) {
	const olderThan = 10 * time.Minute
	const limit = 100
	var total ReconcileResult
	for _, reconcile := range []func(context.Context, time.Duration, int) (ReconcileResult, error){
		ReconcilePending, ReconcilePayouts, ReconcileRefunds, RetryHooks,
	} {
		res, err := reconcile(ctx, olderThan, limit)
		total.Checked += res.Checked
		total.Updated += res.Updated
		total.Failed += res.Failed
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func reconciled(res ReconcileResult) i18n.Text {
	return i18n.Key("Checked :checked, updated :updated, failed :failed.",
		"checked", strconv.Itoa(res.Checked), "updated", strconv.Itoa(res.Updated), "failed", strconv.Itoa(res.Failed))
}
