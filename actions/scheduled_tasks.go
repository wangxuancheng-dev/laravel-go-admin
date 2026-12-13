package actions

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/internal/i18n"
	"app/internal/taskrun"
	"app/internal/tenancy"
	"app/models"
)

const (
	scheduledTaskRunKeepDefault = 90 * 24 * time.Hour
	scheduledTaskRunKeepMinute  = 7 * 24 * time.Hour
	scheduledTaskRunKeepSecond  = 24 * time.Hour
)

// WithRunOutput attaches buffers tasks write into with WriteRunOutput and
// NoteTenantTaskResult.
func WithRunOutput(ctx context.Context) context.Context {
	return taskrun.WithOutput(ctx)
}

// WriteRunOutput appends line to the current run's output, if any.
func WriteRunOutput(ctx context.Context, line i18n.Text) {
	taskrun.Write(ctx, line)
}

// RunOutput returns the lines collected for this run.
func RunOutput(ctx context.Context) i18n.Lines {
	return taskrun.Output(ctx)
}

// NoteTenantTaskResult records one tenant's outcome for the current platform
// run; output may be the zero Text.
func NoteTenantTaskResult(ctx context.Context, tenant models.Tenant, started, finished time.Time, runErr error, output i18n.Text) {
	taskrun.NoteTenant(ctx, tenant, started, finished, runErr, output)
}

// ScheduledTaskRunKeep is how long runs for a schedule expression are kept.
// Second- and minute-level tasks drop sooner so the table does not fill up.
func ScheduledTaskRunKeep(expression string) time.Duration {
	e := strings.ToLower(strings.TrimSpace(expression))
	switch {
	case strings.Contains(e, "second"):
		return scheduledTaskRunKeepSecond
	case strings.Contains(e, "minute"):
		return scheduledTaskRunKeepMinute
	default:
		return scheduledTaskRunKeepDefault
	}
}

// RecordScheduledTaskRun stores how a scheduled task went on the platform
// database, writes any noted per-tenant results, and drops history older than
// keep (or the default when keep is not positive).
func RecordScheduledTaskRun(ctx context.Context, name string, started, finished time.Time, runErr error, trigger string, operator *models.User, keep time.Duration, output i18n.Lines) error {
	platform := tenancy.Platform(ctx)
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
		if len(message) > taskrun.ErrorMax {
			message = message[:taskrun.ErrorMax]
		}
		run.Error = &message
	}
	if len(output) > 0 {
		run.Output = &output
	}
	if operator != nil {
		run.OperatorID = &operator.ID
	}
	if err := model.Create(platform, &run); err != nil {
		return err
	}

	if err := flushTenantTaskResults(ctx, platform, name, run.ID); err != nil {
		return err
	}

	if keep <= 0 {
		keep = scheduledTaskRunKeepDefault
	}
	cutoff := finished.Add(-keep)
	if _, err := model.Query[models.ScheduledTaskRun]().
		Where("task_name", "=", name).
		Where("finished_at", "<", cutoff).
		Delete(platform); err != nil {
		return err
	}
	_, err := model.Query[models.ScheduledTaskTenantRun]().
		Where("task_name", "=", name).
		Where("finished_at", "<", cutoff).
		Delete(platform)
	return err
}

func flushTenantTaskResults(ctx, platform context.Context, taskName string, runID int64) error {
	notes := taskrun.SnapshotNotes(ctx)
	if len(notes) == 0 {
		return nil
	}

	rows := make([]models.ScheduledTaskTenantRun, 0, len(notes))
	id := runID
	for _, note := range notes {
		rows = append(rows, models.ScheduledTaskTenantRun{
			RunID:      &id,
			TaskName:   taskName,
			TenantID:   note.TenantID,
			TenantCode: note.TenantCode,
			StartedAt:  note.StartedAt,
			FinishedAt: note.FinishedAt,
			DurationMs: note.FinishedAt.Sub(note.StartedAt).Milliseconds(),
			Success:    note.Success,
			Error:      note.Error,
			Output:     note.Output,
		})
	}
	return model.CreateMany(platform, rows)
}
