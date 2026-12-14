package models

import (
	"strings"
	"time"
)

// APIClient is a server-to-server credential (third-party integrations).
// UserID nil means a tenant service account authorized only by scopes.
type APIClient struct {
	ID         int64      `json:"id"`
	UserID     *int64     `json:"user_id"`
	Name       string     `json:"name"`
	KeyHash    string     `json:"-"`
	Scopes     string     `json:"scopes"`
	AllowedIPs string     `json:"allowed_ips"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	User       *User      `json:"user,omitzero" model:"belongs_to"`
}

// IPList is the client's allowed IPs and CIDRs; empty allows any address.
func (c APIClient) IPList() []string {
	var out []string
	for entry := range strings.SplitSeq(c.AllowedIPs, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			out = append(out, entry)
		}
	}
	return out
}

func (c APIClient) IsService() bool {
	return c.UserID == nil
}
