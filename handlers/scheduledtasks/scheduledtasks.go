// Package scheduledtasks lists the scheduled tasks with their last run and
// lets an operator run one by hand.
package scheduledtasks

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/commands"
	"app/internal/tenancy"
	"app/models"
)

// lockFor outlasts any task; the lock is released when the run ends.
const lockFor = time.Hour

type taskRow struct {
	Name       string                   `json:"name"`
	Expression string                   `json:"expression"`
	LastRun    *models.ScheduledTaskRun `json:"last_run"`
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
		row := taskRow{Name: def.Name, Expression: def.Expression}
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
		started := date.Now(ctx)
		runErr = def.Run(ctx)
		return actions.RecordScheduledTaskRun(ctx, def.Name, started, date.Now(ctx), runErr, models.TaskTriggerManual, operator)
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
