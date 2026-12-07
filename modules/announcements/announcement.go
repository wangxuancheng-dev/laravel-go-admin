package announcements

import (
	"time"

	"app/models"
)

// Announcement is a workspace's own post, or the copy of a platform broadcast
// (PlatformID set), which only the platform edits.
type Announcement struct {
	ID int64 `json:"id"`
	// AuthorID is empty for platform copies.
	AuthorID    *int64       `json:"author_id"`
	PlatformID  *int64       `json:"platform_id"`
	Title       string       `json:"title"`
	Body        string       `json:"body"`
	PinnedAt    *time.Time   `json:"pinned_at"`
	PublishedAt *time.Time   `json:"published_at"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	DeletedAt   *time.Time   `json:"deleted_at,omitempty"`
	Author      *models.User `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

// AnnouncementRead records that a user has read an announcement.
type AnnouncementRead struct {
	ID             int64     `json:"id"`
	UserID         int64     `json:"user_id"`
	AnnouncementID int64     `json:"announcement_id"`
	ReadAt         time.Time `json:"read_at"`
}

// PlatformAnnouncement is a broadcast the platform console writes; the
// Broadcast job copies it into every tenant. It lives in the platform
// database, so its body can't point at a tenant's media files.
type PlatformAnnouncement struct {
	ID          int64        `json:"id"`
	AuthorID    *int64       `json:"author_id"`
	Title       string       `json:"title"`
	Body        string       `json:"body"`
	PinnedAt    *time.Time   `json:"pinned_at"`
	PublishedAt *time.Time   `json:"published_at"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	DeletedAt   *time.Time   `json:"deleted_at,omitempty"`
	Author      *models.User `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}
