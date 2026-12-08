package models

import "time"

const (
	TaskTriggerCron   = "cron"
	TaskTriggerManual = "manual"
)

// ScheduledTaskRun records one run of a scheduled task, by the scheduler or
// by an operator (platform database).
type ScheduledTaskRun struct {
	ID         int64     `json:"id"`
	TaskName   string    `json:"task_name"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	DurationMs int64     `json:"duration_ms"`
	Success    bool      `json:"success"`
	Error      *string   `json:"error"`
	Output     *string   `json:"output"`
	Trigger    string    `json:"trigger"`
	OperatorID *int64    `json:"operator_id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
