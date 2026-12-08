package actions

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
)

const (
	scheduledTaskRunKeepDefault = 90 * 24 * time.Hour
	scheduledTaskRunKeepMinute  = 7 * 24 * time.Hour
	scheduledTaskRunKeepSecond  = 24 * time.Hour
	scheduledTaskErrorMax       = 2000
	scheduledTaskOutputMax      = 8000
)

type runOutputKey struct{}

// WithRunOutput attaches a buffer tasks write into with WriteRunOutput.
func WithRunOutput(ctx context.Context) context.Context {
	return context.WithValue(ctx, runOutputKey{}, &strings.Builder{})
}

// WriteRunOutput appends a line to the current run's output, if any.
func WriteRunOutput(ctx context.Context, format string, args ...any) {
	buf, _ := ctx.Value(runOutputKey{}).(*strings.Builder)
	if buf == nil {
		return
	}
	if buf.Len() > 0 {
		buf.WriteByte('\n')
	}
	fmt.Fprintf(buf, format, args...)
}

// RunOutput returns the text collected for this run.
func RunOutput(ctx context.Context) string {
	buf, _ := ctx.Value(runOutputKey{}).(*strings.Builder)
	if buf == nil {
		return ""
	}
	return buf.String()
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
// database, and drops the task's runs older than keep (or the default when
// keep is not positive).
func RecordScheduledTaskRun(ctx context.Context, name string, started, finished time.Time, runErr error, trigger string, operator *models.User, keep time.Duration, output string) error {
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
	if output = strings.TrimSpace(output); output != "" {
		if len(output) > scheduledTaskOutputMax {
			const mark = "\n… (truncated)"
			keep := scheduledTaskOutputMax - len(mark)
			if keep < 0 {
				keep = 0
			}
			output = output[:keep] + mark
		}
		run.Output = &output
	}
	if operator != nil {
		run.OperatorID = &operator.ID
	}
	if err := model.Create(ctx, &run); err != nil {
		return err
	}

	if keep <= 0 {
		keep = scheduledTaskRunKeepDefault
	}
	_, err := model.Query[models.ScheduledTaskRun]().
		Where("task_name", "=", name).
		Where("finished_at", "<", finished.Add(-keep)).
		Delete(ctx)
	return err
}
