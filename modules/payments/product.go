package payments

import (
	"context"
	"math"
	"strconv"
	"time"

	"go.laravel.com/lang"

	"go.laravel.com/validation"
	"go.laravel.com/web"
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
	RequiresBank bool   `json:"requires_bank" db:",default"`
	Status       string `json:"status" db:",default"`
	// Used is set by the product's first payment or payout, which finds its
	// credential through the product from then on. A platform product's payments
	// may be in any tenant's database, so they can't be counted instead.
	Used      bool      `json:"-" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Product) TableName() string { return "payment_products" }

// AmountRangeOK reports whether a whole major-unit amount meets the product's inclusive limits.
func (p Product) AmountRangeOK(major int64) bool {
	return (p.MinAmount == 0 || major >= p.MinAmount) && major <= p.maxMajor()
}

// maxMajor is the product's upper limit, or with none set the largest whole
// amount whose minor units still fit in an int64, so ScaleAmount can't wrap
// a huge amount around to a small or negative one.
func (p Product) maxMajor() int64 {
	limit := int64(math.MaxInt64)
	if p.AmountScale > 1 {
		limit /= p.AmountScale
	}
	if p.MaxAmount > 0 && p.MaxAmount < limit {
		return p.MaxAmount
	}
	return limit
}

// AssertMajorInRange checks major units against product min/max (0 = no bound).
func AssertMajorInRange(ctx context.Context, product Product, major int64) error {
	if product.AmountRangeOK(major) {
		return nil
	}
	minMajor, maxMajor := strconv.FormatInt(product.MinAmount, 10), strconv.FormatInt(product.maxMajor(), 10)
	var message string
	switch {
	case product.MinAmount > 0 && (product.MaxAmount > 0 || major > product.maxMajor()):
		message = lang.Get(ctx, "Amount must be between :min and :max.", "min", minMajor, "max", maxMajor)
	case product.MinAmount > 0:
		message = lang.Get(ctx, "Amount must be at least :min.", "min", minMajor)
	default:
		message = lang.Get(ctx, "Amount must be at most :max.", "max", maxMajor)
	}
	return inputError("amount", message)
}

func inputError(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}
