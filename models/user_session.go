package models

import "time"

// UserSession is one browser signed in to a user's account. Deleting it signs
// that browser out on its next request.
type UserSession struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	KnownDeviceID *int64    `json:"-"`
	IPAddress     *string   `json:"ip_address"`
	UserAgent     *string   `json:"user_agent"`
	LastActiveAt  time.Time `json:"last_active_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// KnownDevice is a browser a user has signed in on, kept after signing out so
// a sign-in from a browser they haven't used can be reported to them.
type KnownDevice struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	TokenHash  string    `json:"-"`
	LastSeenAt time.Time `json:"last_seen_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
