package articles

import (
	"context"
	"strconv"

	"app/modules/media"
)

const usableType = "article"

func init() {
	media.RegisterUsable(media.Usable{
		Type:        usableType,
		Label:       "Article",
		SourceLabel: "Article editor",
		Href:        func(id int64) string { return "/articles/" + strconv.FormatInt(id, 10) + "/edit" },
	})
}

func syncArticleMedia(ctx context.Context, article Article) error {
	body := ""
	if article.Body != nil {
		body = *article.Body
	}
	return media.SyncUsages(ctx, usableType, article.ID, article.Title, body)
}

func clearArticleMedia(ctx context.Context, article Article) error {
	return media.ClearUsages(ctx, usableType, article.ID)
}
