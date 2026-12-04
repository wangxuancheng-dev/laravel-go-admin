package media

import (
	"time"

	"go.laravel.com/model"

	"app/models"
)

type MediaFile struct {
	ID        int64        `json:"id"`
	UserID    int64        `json:"user_id"`
	Name      string       `json:"name"`
	Path      string       `json:"path"`
	Mime      string       `json:"mime"`
	Size      int64        `json:"size"`
	UploadID  *string      `json:"upload_id"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
	DeletedAt *time.Time   `json:"deleted_at,omitempty"`
	User      *models.User `json:"user,omitzero" model:"belongs_to"`
}

// Active keeps files that have not been soft-deleted.
func (MediaFile) Active(q *model.Builder[MediaFile]) *model.Builder[MediaFile] {
	return q.WhereNull("deleted_at")
}
