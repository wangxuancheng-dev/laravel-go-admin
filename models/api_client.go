package models

import "time"

// APIClient is a server-to-server credential (third-party integrations).
// UserID nil means a tenant service account authorized only by scopes.
type APIClient struct {
	ID         int64      `json:"id"`
	UserID     *int64     `json:"user_id"`
	Name       string     `json:"name"`
	KeyHash    string     `json:"-"`
	Scopes     string     `json:"scopes"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	User       *User      `json:"user,omitzero" model:"belongs_to"`
}

func (c APIClient) IsService() bool {
	return c.UserID == nil
}
