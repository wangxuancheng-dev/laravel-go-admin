// Package taskrun holds buffers scheduled tasks write into while they run.
// Modules (e.g. media) and commands both use it so recording output does not
// create an actions -> settings -> media import cycle.
package taskrun

import (
	"context"
	"sync"
	"time"

	"app/internal/i18n"
	"app/models"
)

const (
	ErrorMax = 2000
	// LinesMax caps a run's output; a task over it keeps its first lines.
	LinesMax = 200
)

type runOutputKey struct{}
type tenantRunsKey struct{}

// Note is one tenant's outcome for the current platform run.
type Note struct {
	TenantID   int64
	TenantCode string
	StartedAt  time.Time
	FinishedAt time.Time
	Success    bool
	Error      *string
	Output     *i18n.Text
}

type outputBuffer struct {
	mu    sync.Mutex
	lines i18n.Lines
}

type tenantRunBuffer struct {
	mu    sync.Mutex
	notes []Note
}

// WithOutput attaches buffers tasks write into with Write and NoteTenant.
func WithOutput(ctx context.Context) context.Context {
	ctx = context.WithValue(ctx, runOutputKey{}, &outputBuffer{})
	ctx = context.WithValue(ctx, tenantRunsKey{}, &tenantRunBuffer{})
	return ctx
}

// Write appends line to the current run's output, if any.
func Write(ctx context.Context, line i18n.Text) {
	buf, _ := ctx.Value(runOutputKey{}).(*outputBuffer)
	if buf == nil {
		return
	}
	buf.mu.Lock()
	defer buf.mu.Unlock()
	switch {
	case len(buf.lines) < LinesMax:
		buf.lines = append(buf.lines, line)
	case len(buf.lines) == LinesMax:
		buf.lines = append(buf.lines, i18n.Key("… (output truncated)"))
	}
}

// Output returns the lines collected for this run.
func Output(ctx context.Context) i18n.Lines {
	buf, _ := ctx.Value(runOutputKey{}).(*outputBuffer)
	if buf == nil {
		return nil
	}
	buf.mu.Lock()
	defer buf.mu.Unlock()
	return append(i18n.Lines(nil), buf.lines...)
}

// NoteTenant records one tenant's outcome for the current platform run;
// output may be the zero Text.
func NoteTenant(ctx context.Context, tenant models.Tenant, started, finished time.Time, runErr error, output i18n.Text) {
	buf, _ := ctx.Value(tenantRunsKey{}).(*tenantRunBuffer)
	if buf == nil {
		return
	}
	note := Note{
		TenantID:   tenant.ID,
		TenantCode: tenant.Code,
		StartedAt:  started,
		FinishedAt: finished,
		Success:    runErr == nil,
	}
	if runErr != nil {
		message := runErr.Error()
		if len(message) > ErrorMax {
			message = message[:ErrorMax]
		}
		note.Error = &message
	}
	if !output.IsZero() {
		note.Output = &output
	}
	buf.mu.Lock()
	buf.notes = append(buf.notes, note)
	buf.mu.Unlock()
}

// SnapshotNotes returns a copy of buffered per-tenant notes.
func SnapshotNotes(ctx context.Context) []Note {
	buf, _ := ctx.Value(tenantRunsKey{}).(*tenantRunBuffer)
	if buf == nil {
		return nil
	}
	buf.mu.Lock()
	defer buf.mu.Unlock()
	return append([]Note(nil), buf.notes...)
}
