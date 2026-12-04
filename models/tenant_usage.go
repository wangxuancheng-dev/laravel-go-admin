package models

import "time"

// TenantUsage is one tenant's API calls on one UTC day, rolled up hourly from
// the tenant's metering counters so the platform can rank tenants with SQL.
type TenantUsage struct {
	ID        int64     `json:"id"`
	TenantID  int64     `json:"tenant_id"`
	Day       string    `json:"day"`
	APICalls  int64     `json:"api_calls"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (TenantUsage) TableName() string { return "tenant_usage" }
