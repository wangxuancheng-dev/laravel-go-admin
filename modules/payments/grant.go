package payments

import "time"

// TenantProductGrant (platform DB) opens a platform product to a tenant.
type TenantProductGrant struct {
	ID               int64     `json:"id"`
	TenantID         int64     `json:"tenant_id"`
	PaymentProductID int64     `json:"payment_product_id"`
	Enabled          bool      `json:"enabled" db:",default"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (TenantProductGrant) TableName() string { return "tenant_payment_products" }
