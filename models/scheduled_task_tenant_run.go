package models

import (
	"time"

	"app/internal/i18n"
)

// ScheduledTaskTenantRun is one tenant's outcome inside a platform scheduled
// task run (platform database).
type ScheduledTaskTenantRun struct {
	ID         int64      `json:"id"`
	RunID      *int64     `json:"run_id"`
	TaskName   string     `json:"task_name"`
	TenantID   int64      `json:"tenant_id"`
	TenantCode string     `json:"tenant_code"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt time.Time  `json:"finished_at"`
	DurationMs int64      `json:"duration_ms"`
	Success    bool       `json:"success"`
	Error      *string    `json:"error"`
	Output     *i18n.Text `json:"-"` // rendered per reader by the handler
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}
