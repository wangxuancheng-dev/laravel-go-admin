package articles

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/events"
	"app/internal/softdelete"
)

// The web and API handlers both go through these, so a side effect added here
// reaches every entry point. The article and its media usages commit together,
// and events wait for the commit, so a failed write never announces a change
// or leaves a file it uses looking unused.

func create(ctx context.Context, authorID int64, form *ArticleForm) (Article, error) {
	article := Article{UserID: &authorID}
	form.fill(&article)
	if err := prepareArticleMedia(ctx, form); err != nil {
		return article, err
	}
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &article); err != nil {
			return err
		}
		if err := syncArticleMedia(tx, article); err != nil {
			return err
		}
		return publishAfterCommit(tx, Created{Article: article})
	})
	return article, err
}

func update(ctx context.Context, article *Article, form *ArticleForm) error {
	if err := prepareArticleMedia(ctx, form); err != nil {
		return err
	}
	form.fill(article)
	article.stampPublished(ctx)
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Save(tx, article); err != nil {
			return err
		}
		if err := syncArticleMedia(tx, *article); err != nil {
			return err
		}
		return publishAfterCommit(tx, Updated{Article: *article})
	})
}

func trash(ctx context.Context, article *Article) error {
	if err := softdelete.Delete(ctx, article); err != nil {
		return err
	}
	events.Publish(ctx, Deleted{Article: *article})
	return nil
}

// forceDelete drops the article and its media usages together.
func forceDelete(ctx context.Context, article *Article) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := clearArticleMedia(tx, *article); err != nil {
			return err
		}
		return softdelete.ForceDelete(tx, article)
	})
}

func publishAfterCommit(tx context.Context, event any) error {
	return db.AfterCommit(tx, func(ctx context.Context) error {
		events.Publish(ctx, event)
		return nil
	})
}
