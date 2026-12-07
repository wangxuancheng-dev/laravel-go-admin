package actions

import (
	"context"
	"time"

	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
)

const (
	scheduledTaskRunHistory = 90 * 24 * time.Hour
	scheduledTaskErrorMax   = 2000
)

// RecordScheduledTaskRun stores how a scheduled task went on the platform
// database, and drops the task's runs older than the history it keeps.
func RecordScheduledTaskRun(ctx context.Context, name string, started, finished time.Time, runErr error, trigger string, operator *models.User) error {
	ctx = tenancy.Platform(ctx)
	run := models.ScheduledTaskRun{
		TaskName:   name,
		StartedAt:  started,
		FinishedAt: finished,
		DurationMs: finished.Sub(started).Milliseconds(),
		Success:    runErr == nil,
		Trigger:    trigger,
	}
	if runErr != nil {
		message := runErr.Error()
		if len(message) > scheduledTaskErrorMax {
			message = message[:scheduledTaskErrorMax]
		}
		run.Error = &message
	}
	if operator != nil {
		run.OperatorID = &operator.ID
	}
	if err := model.Create(ctx, &run); err != nil {
		return err
	}

	_, err := model.Query[models.ScheduledTaskRun]().
		Where("task_name", "=", name).
		Where("finished_at", "<", finished.Add(-scheduledTaskRunHistory)).
		Delete(ctx)
	return err
}
