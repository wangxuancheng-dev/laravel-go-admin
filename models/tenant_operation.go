package models

import "time"

const (
	OperationMigrate        = "migrate"
	OperationBackup         = "backup"
	OperationRestore        = "restore"
	OperationDelete         = "delete"
	OperationMigrateStorage = "migrate_storage"

	OperationQueued    = "queued"
	OperationRunning   = "running"
	OperationSucceeded = "succeeded"
	OperationFailed    = "failed"
)

// TenantOperation records one queued maintenance task on a tenant (platform
// database). It keeps the tenant's code because the tenant may be deleted.
type TenantOperation struct {
	ID           int64      `json:"id"`
	TenantID     int64      `json:"tenant_id"`
	TenantCode   string     `json:"tenant_code"`
	Kind         string     `json:"kind"`
	Status       string     `json:"status"`
	Backup       *string    `json:"backup"`
	Message      *string    `json:"message"`
	OperatorID   *int64     `json:"operator_id"`
	OperatorName string     `json:"operator_name"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (o TenantOperation) IsActive() bool {
	return o.Status == OperationQueued || o.Status == OperationRunning
}
