package models

import (
	"time"

	"go.laravel.com/crypt"
)

type WebhookEndpoint struct {
	ID        int64                   `json:"id"`
	URL       string                  `json:"url"`
	Secret    crypt.Encrypted[string] `json:"-"`
	Events    string                  `json:"events"` // comma-separated event names or *
	Active    bool                    `json:"active" db:",default"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

type WebhookDelivery struct {
	ID                int64            `json:"id"`
	WebhookEndpointID int64            `json:"webhook_endpoint_id"`
	Event             string           `json:"event"`
	Payload           string           `json:"payload"`
	Status            string           `json:"status"` // success | failed
	Attempt           int              `json:"attempt"`
	ResponseStatus    *int             `json:"response_status"`
	Error             *string          `json:"error"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	Endpoint          *WebhookEndpoint `json:"endpoint,omitzero" model:"belongs_to,foreign_key=webhook_endpoint_id"`
}
