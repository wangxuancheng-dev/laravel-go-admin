package billing

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/schedule"

	"app/actions"
	"app/actions/tenants"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/notifications"
)

func scheduledTasks() []module.ScheduledTask {
	return []module.ScheduledTask{
		{
			Name: "remind-ending-plans", Expression: "Daily at 09:00", Scope: module.TaskScopeTenants,
			Description: "Notifies operators and billing managers when a plan or trial ends in 7 days or 1 day.",
			Run:         RemindEndingPlans, Every: dailyAt("09:00"),
		},
	}
}

func dailyAt(at string) func(*schedule.Task) *schedule.Task {
	return func(task *schedule.Task) *schedule.Task { return task.DailyAt(at) }
}

// RemindEndingPlans warns before a paid plan or trial drops to free: a week
// ahead and again on the last day. Each run looks at a one-day slice of each
// window, so a daily run reminds every tenant exactly twice without keeping
// track of who was told. Operators who manage tenants hear about every
// tenant; each ready tenant's billing managers hear about their own.
func RemindEndingPlans(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		actions.WriteRunOutput(ctx, i18n.Key("Tenancy is off; nothing to do."))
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
				actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), err, i18n.Key(":days-day window.", "days", strconv.Itoa(days)))
				errs = append(errs, fmt.Errorf("%s: %w", tenant.Code, err))
				continue
			}
			actions.NoteTenantTaskResult(ctx, tenant, started, date.Now(ctx), nil, i18n.Key("Reminded (:days-day window).", "days", strconv.Itoa(days)))
			reminded++
		}
	}
	actions.WriteRunOutput(ctx, i18n.Key("Sent plan-ending reminders for :n tenants.", "n", strconv.Itoa(reminded)))
	return errors.Join(errs...)
}

func remindEndingPlan(ctx context.Context, tenant models.Tenant) error {
	what := "plan"
	if tenant.PlanExpiresAt == nil {
		what = "trial"
	}
	at := tenant.Deadline().UTC().Format("2006-01-02 15:04") + " UTC"
	title := i18n.Key("Plan ending soon")
	platformKey := "The :plan plan of :name (:code) ends on :date."
	tenantKey := "Your :plan plan ends on :date. Renew to keep its features."
	if what == "trial" {
		platformKey = "The :plan trial of :name (:code) ends on :date."
		tenantKey = "Your :plan trial ends on :date. Renew to keep its features."
	}

	body := i18n.Key(platformKey, "plan", tenant.Plan, "name", tenant.Name, "code", tenant.Code, "date", at)
	err := actions.NotifyUsersWith(tenancy.Platform(ctx), "platform.tenants.manage",
		notifications.Notice{Type: models.NotifyPlanEnding, Title: title, Body: body})
	actions.NotifyOperatorsGroup(ctx, models.NotifyPlanEnding, title, body)
	if tenant.Status != models.TenantReady {
		return err
	}

	tenantCtx, enterErr := tenancy.Enter(ctx, tenant)
	if enterErr != nil {
		return errors.Join(err, enterErr)
	}
	body = i18n.Key(tenantKey, "plan", tenant.Plan, "date", at)
	err = errors.Join(err, actions.NotifyUsersWith(tenantCtx, "billing.manage",
		notifications.Notice{Type: models.NotifyPlanEnding, Title: title, Body: body}))
	actions.NotifyWorkspaceGroup(tenantCtx, models.NotifyPlanEnding, title, body)
	return err
}
