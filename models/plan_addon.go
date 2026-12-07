package models

import "time"

// PlanAddon is a recurring extra sold next to a plan at checkout, billed at
// its own Stripe price; kept on the platform database.
type PlanAddon struct {
	ID          int64     `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	StripePrice string    `json:"stripe_price"`
	Description string    `json:"description"`
	Sort        int       `json:"sort"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TenantAddon records that a tenant's Stripe subscription includes (or once
// included) an add-on; kept on the platform database.
type TenantAddon struct {
	ID        int64     `json:"id"`
	TenantID  int64     `json:"tenant_id"`
	AddonID   int64     `json:"addon_id"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
