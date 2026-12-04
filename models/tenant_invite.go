package models

import "time"

// TenantInvite is a one-time platform-issued registration code for a tenant.
type TenantInvite struct {
	ID         int64      `json:"id"`
	TenantID   int64      `json:"tenant_id"`
	Code       string     `json:"code"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ConsumedAt *time.Time `json:"consumed_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	Tenant     *Tenant    `json:"tenant,omitzero" model:"belongs_to"`
}

func (i TenantInvite) IsOpen(now time.Time) bool {
	return i.ConsumedAt == nil && i.ExpiresAt.After(now)
}
