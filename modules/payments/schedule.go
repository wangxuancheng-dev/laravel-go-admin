package payments

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/schedule"

	"app/internal/module"
	"app/internal/taskrun"
	"app/internal/tenancy"
)

func scheduledTasks() []module.ScheduledTask {
	return []module.ScheduledTask{
		{
			Name: "reconcile-pending-payments", Expression: "Every five minutes", Scope: module.TaskScopeTenants,
			Description: "Asks each channel about collects still pending after 10 minutes and applies paid or failed answers.",
			Run:         scheduleReconcilePending, Every: (*schedule.Task).EveryFiveMinutes,
		},
	}
}

func scheduleReconcilePending(ctx context.Context) error {
	const olderThan = 10 * time.Minute
	const limit = 100
	if !tenancy.Enabled(ctx) {
		res, err := ReconcilePending(ctx, olderThan, limit)
		if err != nil {
			return err
		}
		taskrun.Write(ctx, "checked %d, updated %d, failed %d", res.Checked, res.Updated, res.Failed)
		return nil
	}

	total := ReconcileResult{}
	scopes := 0
	note := func(ctx context.Context) error {
		started := date.Now(ctx)
		res, err := ReconcilePending(ctx, olderThan, limit)
		out := fmt.Sprintf("checked %d, updated %d, failed %d", res.Checked, res.Updated, res.Failed)
		if tenant := tenancy.From(ctx).Tenant; tenant != nil {
			taskrun.NoteTenant(ctx, *tenant, started, date.Now(ctx), err, out)
		} else {
			taskrun.Write(ctx, "platform: %s", out)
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
	taskrun.Write(ctx, "checked %d, updated %d, failed %d across %d databases", total.Checked, total.Updated, total.Failed, scopes)
	return nil
}
