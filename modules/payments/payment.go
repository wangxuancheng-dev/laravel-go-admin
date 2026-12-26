// Package payments is the shared payment core: one backend for create,
// notify, query and refund. Provider plugins register through
// module.PaymentProviders; billing and later shop modules are consumers.
package payments

import "time"

const (
	StatusPending  = "pending"
	StatusPaid     = "paid"
	StatusFailed   = "failed"
	StatusRefunded = "refunded"

	CheckoutRedirect = "redirect"
	CheckoutQRCode   = "qrcode"
	CheckoutParams   = "params"
)

// Payment is one charge attempt recorded by the core before a provider is called.
type Payment struct {
	ID               int64      `json:"id"`
	Provider         string     `json:"provider"`
	ProviderRef      *string    `json:"provider_ref"`
	Status           string     `json:"status" db:",default"`
	Source           string     `json:"source"`
	SourceID         string     `json:"source_id"`
	Amount           int64      `json:"amount" db:",default"`
	AmountScale      int64      `json:"amount_scale" db:",default"`
	Currency         string     `json:"currency" db:",default"`
	Metadata         string     `json:"metadata" db:",default"`
	IdempotencyKey   string     `json:"idempotency_key"`
	PaidAt           *time.Time `json:"paid_at"`
	BillingAppliedAt *time.Time `json:"billing_applied_at"`
	HooksDue         bool       `json:"-" db:",default"` // see hooks.go
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}
