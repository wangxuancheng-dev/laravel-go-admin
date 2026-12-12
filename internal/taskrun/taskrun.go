// Package taskrun holds buffers scheduled tasks write into while they run.
// Modules (e.g. media) and commands both use it so recording output does not
// create an actions -> settings -> media import cycle.
package taskrun

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"app/models"
)

const (
	ErrorMax  = 2000
	OutputMax = 8000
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
	Output     *string
}

type tenantRunBuffer struct {
	mu    sync.Mutex
	notes []Note
}

// WithOutput attaches buffers tasks write into with Write and NoteTenant.
func WithOutput(ctx context.Context) context.Context {
	ctx = context.WithValue(ctx, runOutputKey{}, &strings.Builder{})
	ctx = context.WithValue(ctx, tenantRunsKey{}, &tenantRunBuffer{})
	return ctx
}

// Write appends a line to the current run's output, if any.
func Write(ctx context.Context, format string, args ...any) {
	buf, _ := ctx.Value(runOutputKey{}).(*strings.Builder)
	if buf == nil {
		return
	}
	if buf.Len() > 0 {
		buf.WriteByte('\n')
	}
	fmt.Fprintf(buf, format, args...)
}

// Output returns the text collected for this run.
func Output(ctx context.Context) string {
	buf, _ := ctx.Value(runOutputKey{}).(*strings.Builder)
	if buf == nil {
		return ""
	}
	return buf.String()
}

// NoteTenant records one tenant's outcome for the current platform run.
func NoteTenant(ctx context.Context, tenant models.Tenant, started, finished time.Time, runErr error, output string) {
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
	if output = strings.TrimSpace(output); output != "" {
		if len(output) > OutputMax {
			output = Truncate(output)
		}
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

// Truncate shortens run output to OutputMax.
func Truncate(output string) string {
	const mark = "\n… (truncated)"
	keep := OutputMax - len(mark)
	if keep < 0 {
		keep = 0
	}
	return output[:keep] + mark
}
