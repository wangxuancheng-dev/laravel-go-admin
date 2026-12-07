package models

import "time"

// FreePlan is the plan every tenant falls back to when its plan lapses or
// can't be found; the platform can rename it but never remove it.
const FreePlan = "free"

// Tiers are the built-in plans modules declare their defaults for. Every plan
// starts from one of them.
var Tiers = []string{"free", "pro", "enterprise"}

// Plan is a plan tenants can be on, kept on the platform database.
type Plan struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Tier picks the module defaults the plan keeps for any feature or limit
	// the platform hasn't set for it.
	Tier string `json:"tier"`
	// StripePrice is the Stripe price a subscription to the plan is billed at.
	StripePrice string `json:"stripe_price"`
	// PayAmount is the price, in whole PayCurrency units, of PayDays of the
	// plan when a tenant pays with a payment product instead of Stripe; 0
	// means the plan can't be bought that way.
	PayAmount   int64  `json:"pay_amount" db:",default"`
	PayCurrency string `json:"pay_currency" db:",default"`
	PayDays     int    `json:"pay_days" db:",default"`
	// SelfServe offers the plan to tenants at checkout.
	SelfServe bool      `json:"self_serve"`
	Sort      int       `json:"sort"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
