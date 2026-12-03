package models

import "time"

const (
	TenantPending   = "pending"
	TenantReady     = "ready"
	TenantSuspended = "suspended"
)

type Tenant struct {
	ID          int64          `json:"id"`
	Code        string         `json:"code"`
	Name        string         `json:"name"`
	Status      string         `json:"status"`
	Plan        string         `json:"plan" db:",default"`
	DBDriver    string         `json:"db_driver"`
	DatabaseURL string         `json:"-"`
	MigratedAt  *time.Time     `json:"migrated_at"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	Domains     []TenantDomain `json:"domains,omitzero" model:"has_many"`
}

func (t Tenant) IsServing() bool {
	return t.Status == TenantReady
}

type TenantDomain struct {
	ID        int64     `json:"id"`
	TenantID  int64     `json:"tenant_id"`
	Host      string    `json:"host"`
	IsPrimary bool      `json:"is_primary"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Tenant    *Tenant   `json:"tenant,omitzero" model:"belongs_to"`
}
