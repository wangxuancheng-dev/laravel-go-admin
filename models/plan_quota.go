package models

import "time"

// PlanQuota stores a plan's editable limits on the platform database.
type PlanQuota struct {
	ID         int64     `json:"id"`
	Plan       string    `json:"plan"`
	PerMinute  int       `json:"per_minute"`
	PerDay     int       `json:"per_day"`
	StorageMB  int       `json:"storage_mb"`
	Users      int       `json:"users"`
	BackupKeep int       `json:"backup_keep"`
	LogDays    int       `json:"log_days"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
