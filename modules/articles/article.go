package articles

import (
	"time"

	"app/models"
)

type Article struct {
	ID        int64        `json:"id"`
	UserID    int64        `json:"user_id"`
	Title     string       `json:"title"`
	Slug      string       `json:"slug"`
	Body      *string      `json:"body"`
	Published bool         `json:"published"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
	User      *models.User `json:"user,omitzero" model:"belongs_to"`
}
