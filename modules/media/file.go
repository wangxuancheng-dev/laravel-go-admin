package media

import (
	"time"

	"go.laravel.com/model"

	"app/models"
)

// SourceLibrary marks a file uploaded in the media library itself; files
// uploaded from a record's editor carry that record's Usable type instead.
const SourceLibrary = "library"

const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
)

type MediaFile struct {
	ID          int64          `json:"id"`
	UserID      int64          `json:"user_id"`
	Name        string         `json:"name"`
	Path        string         `json:"-"`
	Mime        string         `json:"mime"`
	Size        int64          `json:"size"`
	Checksum    string         `json:"-" db:",default"`
	Source      string         `json:"source" db:",default"`
	Visibility  string         `json:"visibility" db:",default"`
	UploadID    *string        `json:"upload_id"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   *time.Time     `json:"deleted_at,omitempty"`
	User        *models.User   `json:"user,omitzero" model:"belongs_to"`
	Usages      []MediaUsage   `json:"usages,omitzero" model:"has_many"`
	UsagesCount *int           `json:"usages_count,omitzero" model:"count"`
	Variants    []MediaVariant `json:"-" model:"has_many"`
}

// MediaUsage records that a live record still references a media file.
type MediaUsage struct {
	ID          int64      `json:"id"`
	MediaFileID int64      `json:"media_file_id"`
	UsableType  string     `json:"usable_type"`
	UsableID    int64      `json:"usable_id"`
	Label       string     `json:"label"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	MediaFile   *MediaFile `json:"media_file,omitzero" model:"belongs_to"`
}

func (f MediaFile) Private() bool { return f.Visibility == VisibilityPrivate }

// Active keeps files that have not been soft-deleted.
func (MediaFile) Active(q *model.Builder[MediaFile]) *model.Builder[MediaFile] {
	return q.WhereNull("deleted_at")
}
