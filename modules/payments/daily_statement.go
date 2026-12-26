package payments

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/schedule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/notifications"
	"app/oplog"
)

// KeyDailyStatements holds "1" when yesterday's statements are matched every day.
const KeyDailyStatements = "payments.daily_statements"

// NotifyStatement tells of a statement that needs a look.
const NotifyStatement = "payment.statement"

// dailyStatements runs once the channels have yesterday's statement ready:
// Alipay and WeChat publish it by 10:00 Beijing time, and this is 12:00 there.
var dailyStatements = module.TenantSchedule{
	Name: "match-daily-statements", Expression: "Daily at 04:00",
	Description: "Matches yesterday's channel statements in workspaces that turned it on, and alerts on differences.",
	Every:       func(task *schedule.Task) *schedule.Task { return task.DailyAt("04:00") },
	Run:         MatchYesterday,
	Queue:       "tenant",
	Timeout:     10 * time.Minute,
}

// DailyStatements reports whether the workspace matches statements every day.
func DailyStatements(ctx context.Context) (bool, error) {
	value, err := settings.Get(ctx, KeyDailyStatements, "0")
	return value == "1", err
}

// MatchYesterday matches yesterday's statement of every channel the workspace
// has its own account with, and tells who manages payments about differences
// and statements that couldn't be downloaded.
func MatchYesterday(ctx context.Context) error {
	on, err := DailyStatements(ctx)
	if err != nil || !on {
		return err
	}
	day := date.Now(ctx).In(statementZone).AddDate(0, 0, -1).Format(time.DateOnly)
	from, err := parseStatementDay(day)
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range StatementProviders() {
		own, err := model.Query[Credential]().Where("provider", "=", name).Where("status", "=", CredentialActive).Exists(ctx)
		if err != nil {
			return err
		}
		if !own {
			continue
		}
		result, err := MatchStatement(ctx, name, module.PaymentReconcile{From: from, To: from})
		if err != nil {
			errs = append(errs, fmt.Errorf("match %s statement of %s: %w", name, day, err))
			alertStatement(ctx, name, day,
				i18n.Key("Couldn't match the :provider statement of :day", "provider", name, "day", day),
				i18n.Key("Open the statement to try again."))
			continue
		}
		if off := len(result.Items) - result.Counts[MatchOK]; off > 0 {
			alertStatement(ctx, name, day,
				i18n.Key("The :provider statement of :day has differences", "provider", name, "day", day),
				i18n.Key("Rows to check: :n", "n", strconv.Itoa(off)))
		}
	}
	return errors.Join(errs...)
}

func alertStatement(ctx context.Context, provider, day string, title, body i18n.Text) {
	query := url.Values{"provider": {provider}, "day": {day}}
	if err := actions.NotifyUsersWith(ctx, "payments.manage", notifications.Notice{
		Type: NotifyStatement, Title: title, Body: body,
		Href: "/payments/statements?" + query.Encode(),
	}); err != nil {
		laravel.Report(ctx, err)
	}
	actions.NotifyWorkspaceGroup(ctx, NotifyStatement, title, body)
}

type dailyStatementsForm struct {
	Enabled bool `json:"enabled"`
}

// DailyStatementsUpdate is PUT /payments/statements/daily.
func DailyStatementsUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[dailyStatementsForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := DailyStatements(r)
	if err != nil {
		return web.Fail(err)
	}
	value := "0"
	if form.Enabled {
		value = "1"
	}
	if err := settings.Put(r, KeyDailyStatements, value); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{KeyDailyStatements: before}, map[string]any{KeyDailyStatements: form.Enabled})
	i18n.Flash(r, "status", "Settings saved.")
	return web.Redirect(tenancy.Path(r, "/payments/statements"))
}
