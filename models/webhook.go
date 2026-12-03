package models

import "time"

type WebhookEndpoint struct {
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	Secret    string    `json:"-"`
	Events    string    `json:"events"` // comma-separated event names or *
	Active    bool      `json:"active" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
