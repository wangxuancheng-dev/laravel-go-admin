package models

import "time"

// PlanEntitlement is the platform's saved choice of whether plan includes
// feature; a feature without one keeps its module's default.
type PlanEntitlement struct {
	ID        int64     `json:"id"`
	Plan      string    `json:"plan"`
	Feature   string    `json:"feature"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
