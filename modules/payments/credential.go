package payments

import "time"

const (
	CredentialActive   = "active"
	CredentialDisabled = "disabled"
)

// Credential is one merchant account for a payment provider.
type Credential struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Provider  string    `json:"provider"`
	Currency  string    `json:"currency" db:",default"`
	Config    string    `json:"-"` // encrypted JSON
	Status    string    `json:"status" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Credential) TableName() string { return "payment_credentials" }
