package articles

import (
	"time"

	"go.laravel.com/model"

	"app/models"
)

type Article struct {
	ID        int64   `json:"id"`
	UserID    int64   `json:"user_id"`
	Title     string  `json:"title"`
	Slug      string  `json:"slug"`
	Body      *string `json:"body"`
	Published bool    `json:"published"`
	// WatermarkImages serves the body's public images as stamped copies.
	WatermarkImages bool         `json:"watermark_images"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
	DeletedAt       *time.Time   `json:"deleted_at,omitempty"`
	User            *models.User `json:"user,omitzero" model:"belongs_to"`
}

// Active keeps articles that have not been soft-deleted.
func (Article) Active(q *model.Builder[Article]) *model.Builder[Article] {
	return q.WhereNull("deleted_at")
}
