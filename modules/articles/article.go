package articles

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
)

type Article struct {
	ID int64 `json:"id"`
	// UserID is the author, nil once their account is deleted for good.
	UserID    *int64  `json:"user_id"`
	Title     string  `json:"title"`
	Body      *string `json:"body"`
	Published bool    `json:"published"`
	// PublishedAt is the date visitors see and the order they read in: when it
	// was first published, unless someone set another time.
	PublishedAt *time.Time `json:"published_at"`
	// CategoryID is the one category the article is filed under, if any.
	CategoryID *int64 `json:"category_id"`
	// WatermarkImages serves the body's public images as stamped copies.
	WatermarkImages bool `json:"watermark_images"`
	// SeoTitle and SeoDescription replace the title and the body's start in
	// search results and link previews; empty keeps those.
	SeoTitle       string `json:"seo_title"`
	SeoDescription string `json:"seo_description"`
	// HideFromSearch keeps the article out of search engines.
	HideFromSearch bool `json:"hide_from_search"`
	// Unlisted leaves the article out of the visitors' list and the sitemap,
	// such as terms a page links to; its own address still opens it.
	Unlisted  bool             `json:"unlisted"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
	DeletedAt *time.Time       `json:"deleted_at,omitempty"`
	User      *models.User     `json:"user,omitzero" model:"belongs_to"`
	Category  *ArticleCategory `json:"category,omitzero" model:"belongs_to,foreign_key=category_id"`
}

// ArticleCategory groups articles for readers, such as a site's sections.
// Categories are one level, in the order Position gives.
type ArticleCategory struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Position      int       `json:"position"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	ArticlesCount *int      `json:"articles_count,omitzero" model:"count"`
	Articles      []Article `json:"-" model:"has_many,foreign_key=category_id"`
}

func (a *Article) Creating(ctx context.Context) error {
	a.stampPublished(ctx)
	return nil
}

// stampPublished dates an article the first time it is published.
func (a *Article) stampPublished(ctx context.Context) {
	if a.Published && a.PublishedAt == nil {
		a.PublishedAt = new(date.Now(ctx).UTC())
	}
}

// Active keeps articles that have not been soft-deleted.
func (Article) Active(q *model.Builder[Article]) *model.Builder[Article] {
	return q.WhereNull("deleted_at")
}
