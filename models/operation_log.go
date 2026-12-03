package models

import "time"

type OperationLog struct {
	ID        int64     `json:"id"`
	UserID    *int64    `json:"user_id"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	IP        *string   `json:"ip"`
	UserAgent *string   `json:"user_agent"`
	Status    int64     `json:"status"`
	Changes   *string   `json:"changes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	User      *User     `json:"user,omitzero" model:"belongs_to"`
}
