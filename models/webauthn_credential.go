package models

import "time"

type WebAuthnCredential struct {
	ID             int64     `json:"id"`
	UserID         int64     `json:"user_id"`
	Name           string    `json:"name"`
	CredentialID   string    `json:"credential_id"`
	CredentialHash string    `json:"-"`
	CredentialJSON string    `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	User           *User     `json:"user,omitzero" model:"belongs_to"`
}

// TableName keeps "WebAuthn" one word, matching the migration.
func (WebAuthnCredential) TableName() string { return "webauthn_credentials" }
