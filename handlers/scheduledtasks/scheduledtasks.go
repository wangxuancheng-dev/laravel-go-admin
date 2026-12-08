// Package scheduledtasks lists the scheduled tasks with their last run and
// lets an operator run one by hand.
package scheduledtasks

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/commands"
	"app/internal/tenancy"
	"app/models"
)

// lockFor outlasts any task; the lock is released when the run ends.
const lockFor = time.Hour

type taskRow struct {
	Name        string                   `json:"name"`
	Expression  string                   `json:"expression"`
	Description string                   `json:"description"`
	LastRun     *models.ScheduledTaskRun `json:"last_run"`
}

type runRow struct {
	ID           int64     `json:"id"`
	TaskName     string    `json:"task_name"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   time.Time `json:"finished_at"`
	DurationMs   int64     `json:"duration_ms"`
	Success      bool      `json:"success"`
	Error        *string   `json:"error"`
	Output       *string   `json:"output"`
	Trigger      string    `json:"trigger"`
	OperatorID   *int64    `json:"operator_id"`
	OperatorName *string   `json:"operator_name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ShowQuery struct {
	Success string `json:"success"`
}

func (q *ShowQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Success, rule.In("", "1", "0")),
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
		row := taskRow{Name: def.Name, Expression: def.Expression, Description: def.Description}
		switch {
		case err == nil:
			row.LastRun = &last
		case !db.IsNotFound(err):
			return web.Fail(err)
		}
		rows = append(rows, row)
	}
	return inertia.Render("platform/scheduled-tasks/Index", inertia.Props{"tasks": rows})
}

// Show lists past runs for one scheduled task, newest first.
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
	return inertia.Render("platform/scheduled-tasks/Show", inertia.Props{
		"task":    taskRow{Name: def.Name, Expression: def.Expression, Description: def.Description},
		"runs":    page.WithQueryString(),
		"success": q.Success,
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
		inertia.Flash(r, "error", "The task is already running.")
	case runErr != nil:
		inertia.Flash(r, "error", "The task failed. Its result is in the list.")
	default:
		inertia.Flash(r, "status", "Task finished.")
	}
	return web.Back()
}
