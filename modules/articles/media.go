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

// prepareArticleMedia makes the watermarked copies an article will serve,
// before it is saved: stamping writes files, which a rolled-back save
// couldn't take back, and a failure should stop the save rather than a read.
func prepareArticleMedia(ctx context.Context, form *ArticleForm) error {
	if !form.WatermarkImages {
		return nil
	}
	return media.PrepareWatermarks(ctx, form.Body)
}

func clearArticleMedia(ctx context.Context, article Article) error {
	return media.ClearUsages(ctx, usableType, article.ID)
}
