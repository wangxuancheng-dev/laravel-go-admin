// Package scheduledtasks lists the scheduled tasks with their last run and
// lets an operator run one by hand.
package scheduledtasks

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/commands"
	"app/internal/i18n"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/models"
)

// lockFor outlasts any task; the lock is released when the run ends.
const lockFor = time.Hour

type taskRow struct {
	Name        string   `json:"name"`
	Expression  string   `json:"expression"`
	Description string   `json:"description"`
	Scope       string   `json:"scope"`
	LastRun     *lastRun `json:"last_run"`
}

// lastRun and tenantRun are runs with their output in the reader's language.
type lastRun struct {
	models.ScheduledTaskRun
	Output *string `json:"output"`
}

type tenantRun struct {
	models.ScheduledTaskTenantRun
	Output *string `json:"output"`
}

type runRow struct {
	ID           int64       `json:"id"`
	TaskName     string      `json:"task_name"`
	StartedAt    time.Time   `json:"started_at"`
	FinishedAt   time.Time   `json:"finished_at"`
	DurationMs   int64       `json:"duration_ms"`
	Success      bool        `json:"success"`
	Error        *string     `json:"error"`
	Lines        *i18n.Lines `json:"-" db:"output"`
	Output       *string     `json:"output" db:"-"`
	Trigger      string      `json:"trigger"`
	OperatorID   *int64      `json:"operator_id"`
	OperatorName *string     `json:"operator_name"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

type ShowQuery struct {
	Success string `json:"success"`
	Q       string `json:"q"`
	RunID   string `json:"run_id"`
}

func (q *ShowQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Success, rule.In("", "1", "0")),
		rule.Field(&q.Q, rule.Max(50)),
		rule.Field(&q.RunID, rule.Max(20)),
	)
}

func Index(r *web.Request) *web.Response {
	platform := tenancy.Platform(r)
	defs := commands.Tasks()
	rows := make([]taskRow, 0, len(defs))
	for _, def := range defs {
		last, err := model.Query[models.ScheduledTaskRun]().
			Where("task_name", "=", def.Name).
			OrderByDesc("id").
			First(platform)
		row := taskRow{Name: def.Name, Expression: def.Expression, Description: def.Description, Scope: def.Scope}
		switch {
		case err == nil:
			row.LastRun = &lastRun{ScheduledTaskRun: last, Output: render(r, last.Output)}
		case !db.IsNotFound(err):
			return web.Fail(err)
		}
		rows = append(rows, row)
	}
	return inertia.Render("platform/scheduled-tasks/Index", inertia.Props{"tasks": rows})
}

// Show lists past runs for one scheduled task, newest first, plus per-tenant
// detail rows operators use when debugging one workspace.
func Show(r *web.Request) *web.Response {
	def, ok := commands.TaskByName(r.PathValue("name"))
	if !ok {
		return web.Abort(404)
	}
	q, err := r.Query[ShowQuery]()
	if err != nil {
		return web.Fail(err)
	}

	platform := tenancy.Platform(r)
	query := db.Table("scheduled_task_runs as r").
		LeftJoin("users as u", "u.id", "=", "r.operator_id").
		Select(
			"r.id", "r.task_name", "r.started_at", "r.finished_at",
			"r.duration_ms", "r.success", "r.error", "r.output", "r.trigger",
			"r.operator_id", "u.name as operator_name",
			"r.created_at", "r.updated_at",
		).
		Where("r.task_name", "=", def.Name).
		OrderByDesc("r.id")
	switch q.Success {
	case "1":
		query = query.Where("r.success", "=", true)
	case "0":
		query = query.Where("r.success", "=", false)
	}

	page, err := query.CursorPaginate[runRow](platform, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	tenantQuery := model.Query[models.ScheduledTaskTenantRun]().
		Where("task_name", "=", def.Name).
		OrderByDesc("id")
	if code := strings.TrimSpace(q.Q); code != "" {
		tenantQuery = tenantQuery.WhereLike("tenant_code", queryutil.EscapeLike(code)+"%", false)
	}
	if q.RunID != "" {
		id, parseErr := strconv.ParseInt(q.RunID, 10, 64)
		if parseErr != nil {
			return web.Abort(404)
		}
		tenantQuery = tenantQuery.Where("run_id", "=", id)
	}
	switch q.Success {
	case "1":
		tenantQuery = tenantQuery.Where("success", "=", true)
	case "0":
		tenantQuery = tenantQuery.Where("success", "=", false)
	}
	tenantPage, err := tenantQuery.CursorPaginate(platform, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("platform/scheduled-tasks/Show", inertia.Props{
		"task": taskRow{
			Name: def.Name, Expression: def.Expression, Description: def.Description, Scope: def.Scope,
		},
		"runs": page.Map(func(run runRow) runRow {
			run.Output = render(r, run.Lines)
			return run
		}).WithQueryString(),
		"tenant_runs": tenantPage.Map(func(run models.ScheduledTaskTenantRun) tenantRun {
			return tenantRun{ScheduledTaskTenantRun: run, Output: render(r, run.Output)}
		}).WithQueryString(),
		"success": q.Success,
		"q":       strings.TrimSpace(q.Q),
		"run_id":  q.RunID,
	})
}

// Run performs the task in this request and records it as a manual run. A
// lock keeps two operators from running the same task at once.
func Run(r *web.Request) *web.Response {
	def, ok := commands.TaskByName(r.PathValue("name"))
	if !ok {
		return web.Abort(404)
	}

	platform := tenancy.Platform(r)
	operator := authz.User(r)
	lock := tenancy.Cache(platform).Lock("scheduled-task:"+def.Name, lockFor)
	var runErr error
	ran, err := lock.Run(platform, func(ctx context.Context) error {
		runErr = commands.RunTask(ctx, def, models.TaskTriggerManual, operator)
		return nil
	})
	switch {
	case err != nil:
		return web.Fail(err)
	case !ran:
		i18n.Flash(r, "error", "scheduledtasks.already_running")
	case runErr != nil:
		i18n.Flash(r, "error", "scheduledtasks.failed")
	default:
		i18n.Flash(r, "status", "scheduledtasks.finished")
	}
	return web.Back()
}

// render is stored copy in the reader's language, or nil when there is none.
func render[T interface{ In(i18n.Locale) string }](ctx context.Context, stored *T) *string {
	if stored == nil {
		return nil
	}
	text := (*stored).In(i18n.LocaleOf(ctx))
	return &text
}
