package models

import (
	"time"

	"app/internal/i18n"
)

// Notification is an in-app notice. Title and Body are rendered in the
// reader's language when listed (actions.ListNotifications).
type Notification struct {
	ID     int64     `json:"id"`
	UserID int64     `json:"user_id"`
	Type   string    `json:"type"`
	Title  i18n.Text `json:"-"`
	Body   i18n.Text `json:"-"`
	// Href is an optional console path (e.g. /announcements/12) for the full record.
	Href      *string    `json:"href"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
