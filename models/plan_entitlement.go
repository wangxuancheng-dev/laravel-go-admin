package models

import "time"

type PlanEntitlement struct {
	ID        int64     `json:"id"`
	Plan      string    `json:"plan"`
	Feature   string    `json:"feature"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
