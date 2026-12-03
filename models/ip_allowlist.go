package models

import "time"

type IPAllowlistEntry struct {
	ID        int64     `json:"id"`
	CIDR      string    `json:"cidr"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
