package models

import "time"

// PlanLimit is a plan's saved value of one limit a module declares, on the
// platform database; 0 is no limit.
type PlanLimit struct {
	ID        int64     `json:"id"`
	Plan      string    `json:"plan"`
	Slug      string    `json:"slug"`
	Value     int       `json:"value"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
