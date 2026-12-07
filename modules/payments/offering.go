package payments

import "time"

const (
	OfferingSourcePlatform = "platform"
	OfferingSourceLocal    = "local"
)

// Offering (tenant DB) is a C-end method the tenant enabled.
type Offering struct {
	ID        int64     `json:"id"`
	Source    string    `json:"source"` // platform | local
	SourceID  int64     `json:"source_id"`
	Name      string    `json:"name" db:",default"` // optional display override
	Enabled   bool      `json:"enabled" db:",default"`
	SortOrder int       `json:"sort_order" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Offering) TableName() string { return "payment_offerings" }
