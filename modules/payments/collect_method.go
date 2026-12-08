package payments

import "time"

const (
	CollectSourcePlatform = "platform"
	CollectSourceLocal    = "local"
)

// CollectMethod (tenant DB) is a product the tenant enabled for public collect.
type CollectMethod struct {
	ID        int64     `json:"id"`
	Source    string    `json:"source"` // platform | local
	SourceID  int64     `json:"source_id"`
	Name      string    `json:"name" db:",default"` // optional display override
	Enabled   bool      `json:"enabled" db:",default"`
	SortOrder int       `json:"sort_order" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (CollectMethod) TableName() string { return "collect_methods" }
