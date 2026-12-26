package payments

import "time"

const (
	PayoutPending    = "pending"
	PayoutProcessing = "processing"
	PayoutSucceed    = "succeed"
	PayoutFailed     = "failed"
)

// Payout is one disbursement recorded by the core before a provider is called.
type Payout struct {
	ID             int64      `json:"id"`
	Provider       string     `json:"provider"`
	ProviderRef    *string    `json:"provider_ref"`
	Status         string     `json:"status" db:",default"`
	Source         string     `json:"source"`
	SourceID       string     `json:"source_id"`
	Amount         int64      `json:"amount" db:",default"`
	AmountScale    int64      `json:"amount_scale" db:",default"`
	Currency       string     `json:"currency" db:",default"`
	Metadata       string     `json:"metadata" db:",default"`
	IdempotencyKey string     `json:"idempotency_key"`
	FinishedAt     *time.Time `json:"finished_at"`
	HooksDue       bool       `json:"-" db:",default"` // see hooks.go
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// PayoutSucceedEvent is emitted after a payout becomes succeed (once).
type PayoutSucceedEvent struct {
	Payout Payout
}

// PayoutFailedEvent is emitted after a payout is marked failed.
type PayoutFailedEvent struct {
	Payout Payout
}
