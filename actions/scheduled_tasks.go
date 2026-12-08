package actions

import (
	"context"
	"fmt"
	"strings"
	"sync"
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
type tenantRunsKey struct{}

type tenantRunNote struct {
	TenantID   int64
	TenantCode string
	StartedAt  time.Time
	FinishedAt time.Time
	Success    bool
	Error      *string
	Output     *string
}

type tenantRunBuffer struct {
	mu    sync.Mutex
	notes []tenantRunNote
}

// WithRunOutput attaches buffers tasks write into with WriteRunOutput and
// NoteTenantTaskResult.
func WithRunOutput(ctx context.Context) context.Context {
	ctx = context.WithValue(ctx, runOutputKey{}, &strings.Builder{})
	ctx = context.WithValue(ctx, tenantRunsKey{}, &tenantRunBuffer{})
	return ctx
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

// NoteTenantTaskResult records one tenant's outcome for the current platform run.
func NoteTenantTaskResult(ctx context.Context, tenant models.Tenant, started, finished time.Time, runErr error, output string) {
	buf, _ := ctx.Value(tenantRunsKey{}).(*tenantRunBuffer)
	if buf == nil {
		return
	}
	note := tenantRunNote{
		TenantID:   tenant.ID,
		TenantCode: tenant.Code,
		StartedAt:  started,
		FinishedAt: finished,
		Success:    runErr == nil,
	}
	if runErr != nil {
		message := runErr.Error()
		if len(message) > scheduledTaskErrorMax {
			message = message[:scheduledTaskErrorMax]
		}
		note.Error = &message
	}
	if output = strings.TrimSpace(output); output != "" {
		if len(output) > scheduledTaskOutputMax {
			output = truncateOutput(output)
		}
		note.Output = &output
	}
	buf.mu.Lock()
	buf.notes = append(buf.notes, note)
	buf.mu.Unlock()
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
func RecordScheduledTaskRun(ctx context.Context, name string, started, finished time.Time, runErr error, trigger string, operator *models.User, keep time.Duration, output string) error {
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
		if len(message) > scheduledTaskErrorMax {
			message = message[:scheduledTaskErrorMax]
		}
		run.Error = &message
	}
	if output = strings.TrimSpace(output); output != "" {
		if len(output) > scheduledTaskOutputMax {
			output = truncateOutput(output)
		}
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
	buf, _ := ctx.Value(tenantRunsKey{}).(*tenantRunBuffer)
	if buf == nil {
		return nil
	}
	buf.mu.Lock()
	notes := append([]tenantRunNote(nil), buf.notes...)
	buf.mu.Unlock()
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

func truncateOutput(output string) string {
	const mark = "\n… (truncated)"
	keep := scheduledTaskOutputMax - len(mark)
	if keep < 0 {
		keep = 0
	}
	return output[:keep] + mark
}
