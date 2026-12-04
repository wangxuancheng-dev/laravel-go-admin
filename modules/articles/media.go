package articles

import (
	"context"

	"app/modules/media"
)

func syncArticleMedia(ctx context.Context, article Article) error {
	body := ""
	if article.Body != nil {
		body = *article.Body
	}
	return media.SyncUsages(ctx, media.UsableArticle, article.ID, article.Title, body)
}

func clearArticleMedia(ctx context.Context, article Article) error {
	return media.ClearUsages(ctx, media.UsableArticle, article.ID)
}
