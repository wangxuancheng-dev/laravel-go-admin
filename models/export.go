package models

import "time"

const (
	ExportQueued  = "queued"
	ExportRunning = "running"
	ExportReady   = "ready"
	ExportFailed  = "failed"

	ExportKindOperationLogs = "operation_logs"
	ExportKindSecurityLogs  = "security_logs"

	// ExportDir is where finished export files live on the private disk.
	ExportDir = "exports"
)

type Export struct {
	ID     int64   `json:"id"`
	UserID int64   `json:"user_id"`
	Kind   string  `json:"kind"`
	Status string  `json:"status"`
	Path   *string `json:"path"`
	Error  *string `json:"error"`
	Rows   int64   `json:"rows"`
	// Truncated marks a file that stopped at the export row limit.
	Truncated bool      `json:"truncated" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	User      *User     `json:"user,omitzero" model:"belongs_to"`
}
