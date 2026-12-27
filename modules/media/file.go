package media

import (
	"context"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/validation"

	"app/internal/features"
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
	ID int64 `json:"id"`
	// UserID is the uploader, nil once their account is deleted for good.
	UserID   *int64 `json:"user_id"`
	FolderID *int64 `json:"folder_id"`
	Name     string `json:"name"`
	// Alt describes an image for readers who can't see it.
	Alt  string `json:"alt" db:",default"`
	Path string `json:"-"`
	Mime string `json:"mime"`
	Size int64  `json:"size"`
	// Width and Height are an image's pixels as shown (after EXIF
	// orientation); nil until its copies are made, or when it can't be read.
	Width       *int           `json:"width"`
	Height      *int           `json:"height"`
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

// MediaFolder groups files in the library. A file is in at most one.
type MediaFolder struct {
	ID         int64       `json:"id"`
	Name       string      `json:"name"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
	FilesCount *int        `json:"files_count,omitzero" model:"count"`
	Files      []MediaFile `json:"-" model:"has_many,foreign_key=folder_id"`
}

// MediaShare lets anyone holding its link open one file until ExpiresAt.
type MediaShare struct {
	ID          int64        `json:"id"`
	MediaFileID int64        `json:"media_file_id"`
	UserID      int64        `json:"user_id"`
	TokenHash   string       `json:"-"`
	ExpiresAt   time.Time    `json:"expires_at"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	User        *models.User `json:"user,omitzero" model:"belongs_to"`
}

func (f MediaFile) Private() bool { return f.Visibility == VisibilityPrivate }

// Active keeps files that have not been soft-deleted.
func (MediaFile) Active(q *model.Builder[MediaFile]) *model.Builder[MediaFile] {
	return q.WhereNull("deleted_at")
}

// Protected reports whether the current tenant's plan allows private files
// and watermarks. Without it files that are already private stay private and
// can be made public, but nothing new is made private or stamped.
func Protected(ctx context.Context) bool {
	return features.Enabled(ctx, features.MediaProtect)
}

func privateNeedsPlan(ctx context.Context, field validation.Field) error {
	if field.String() == VisibilityPrivate && !Protected(ctx) {
		return field.Fail("Private files need a plan with media protection.")
	}
	return nil
}
