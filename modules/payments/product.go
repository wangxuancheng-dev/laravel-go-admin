package payments

import (
	"strconv"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/i18n"
)

const (
	DirectionCollect = "collect"
	DirectionPayout  = "payout"

	ScopeBilling = "billing"
	ScopeCollect = "collect" // public /pay only; not for workspace billing
	ScopeBoth    = "both"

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
	MinAmount    int64  `json:"min_amount" db:",default"`
	MaxAmount    int64  `json:"max_amount" db:",default"`
	// Params is JSON object of extra driver fields (channel-specific).
	Params string `json:"params" db:",default"`
	// RequiresBank: payout needs a unified bank code (VN yes, CN often no).
	RequiresBank bool      `json:"requires_bank" db:",default"`
	Status       string    `json:"status" db:",default"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Product) TableName() string { return "payment_products" }

// AmountRangeOK reports whether a whole major-unit amount meets the product's inclusive limits.
func (p Product) AmountRangeOK(major int64) bool {
	return (p.MinAmount == 0 || major >= p.MinAmount) && (p.MaxAmount == 0 || major <= p.MaxAmount)
}

// AssertMajorInRange checks major units against product min/max (0 = no bound).
func AssertMajorInRange(product Product, major int64) error {
	if product.AmountRangeOK(major) {
		return nil
	}
	var message string
	switch {
	case product.MinAmount > 0 && product.MaxAmount > 0:
		message = i18n.En("payments.amount_between", "min", strconv.FormatInt(product.MinAmount, 10), "max", strconv.FormatInt(product.MaxAmount, 10))
	case product.MinAmount > 0:
		message = i18n.En("payments.amount_at_least", "min", strconv.FormatInt(product.MinAmount, 10))
	default:
		message = i18n.En("payments.amount_at_most", "max", strconv.FormatInt(product.MaxAmount, 10))
	}
	return &web.InputError{Fields: validation.Errors{{Field: "amount", Messages: []string{message}}}}
}
