package payments

import "time"

const (
	DirectionCollect = "collect"
	DirectionPayout  = "payout"

	ScopeBilling    = "billing"
	ScopeStorefront = "storefront"
	ScopeBoth       = "both"

	ProductActive   = "active"
	ProductDisabled = "disabled"
)

// Product is a sellable / selectable payment method bound to a credential.
type Product struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Provider     string `json:"provider"`
	CredentialID int64  `json:"credential_id"`
	Direction    string `json:"direction"`
	Currency     string `json:"currency"`
	PayMethod    string `json:"pay_method" db:",default"`
	AccountType  string `json:"account_type" db:",default"`
	ScopeUse     string `json:"scope_use" db:",default"`
	AmountScale  int64  `json:"amount_scale" db:",default"`
	// Params is JSON object of extra driver fields (channel-specific).
	Params string `json:"params" db:",default"`
	// RequiresBank: payout needs a unified bank code (VN yes, CN often no).
	RequiresBank bool      `json:"requires_bank" db:",default"`
	Status       string    `json:"status" db:",default"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Product) TableName() string { return "payment_products" }
