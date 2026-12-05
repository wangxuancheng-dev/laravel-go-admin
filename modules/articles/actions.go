package articles

import (
	"context"

	"go.laravel.com/model"

	"app/events"
	"app/internal/softdelete"
)

// The web and API handlers both go through these, so a side effect added here
// reaches every entry point.

func create(ctx context.Context, authorID int64, form *ArticleForm) (Article, error) {
	article := Article{UserID: authorID}
	form.fill(&article)
	if err := model.Create(ctx, &article); err != nil {
		return article, err
	}
	if err := syncArticleMedia(ctx, article); err != nil {
		return article, err
	}
	events.Publish(ctx, Created{Article: article})
	return article, nil
}

func update(ctx context.Context, article *Article, form *ArticleForm) error {
	form.fill(article)
	if err := model.Save(ctx, article); err != nil {
		return err
	}
	if err := syncArticleMedia(ctx, *article); err != nil {
		return err
	}
	events.Publish(ctx, Updated{Article: *article})
	return nil
}

func trash(ctx context.Context, article *Article) error {
	if err := softdelete.Delete(ctx, article); err != nil {
		return err
	}
	events.Publish(ctx, Deleted{Article: *article})
	return nil
}
