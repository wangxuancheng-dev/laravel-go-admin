package models

import "time"

// PlanQuota stores editable API rate limits and media storage per plan on the platform database.
type PlanQuota struct {
	ID        int64     `json:"id"`
	Plan      string    `json:"plan"`
	PerMinute int       `json:"per_minute"`
	PerDay    int       `json:"per_day"`
	StorageMB int       `json:"storage_mb"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
