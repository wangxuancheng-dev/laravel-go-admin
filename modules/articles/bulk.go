package articles

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/events"
	"app/internal/i18n"
	"app/internal/softdelete"
)

type BulkIDs struct {
	IDs []int64 `json:"ids"`
}

func (f *BulkIDs) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(100)))
}

type BulkPublishForm struct {
	IDs       []int64 `json:"ids"`
	Published bool    `json:"published"`
}

func (f *BulkPublishForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(100)))
}

// BulkPublish publishes or unpublishes the selected articles the user may change.
func BulkPublish(r *web.Request) *web.Response {
	form, err := r.Validate[BulkPublishForm]()
	if err != nil {
		return web.Fail(err)
	}
	articles, err := actionable(r).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(articles) == 0 {
		i18n.Flash(r, "error", "No matching articles to update.")
		return web.Back()
	}

	err = db.Transaction(r, func(tx context.Context) error {
		if form.Published {
			if _, err := model.Query[Article]().WhereIn("id", articleIDs(articles)).WhereNull("published_at").Update(tx, db.Values{"published_at": date.Now(tx).UTC()}); err != nil {
				return err
			}
		}
		_, err := model.Query[Article]().WhereIn("id", articleIDs(articles)).Update(tx, db.Values{"published": form.Published})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	for _, article := range articles {
		article.Published = form.Published
		article.stampPublished(r)
		events.Publish(r, Updated{Article: article})
	}

	i18n.Flash(r, "status", "Articles updated.")
	return web.Back()
}

type BulkCategorizeForm struct {
	IDs []int64 `json:"ids"`
	// CategoryID is the category to file the articles under; null takes them out of any.
	CategoryID *int64 `json:"category_id"`
}

func (f *BulkCategorizeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(100)),
		rule.Field(&f.CategoryID, model.Exists[ArticleCategory]()),
	)
}

// BulkCategorize files the selected articles the user may change under one category.
func BulkCategorize(r *web.Request) *web.Response {
	form, err := r.Validate[BulkCategorizeForm]()
	if err != nil {
		return web.Fail(err)
	}
	articles, err := actionable(r).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(articles) == 0 {
		i18n.Flash(r, "error", "No matching articles to update.")
		return web.Back()
	}

	if _, err := model.Query[Article]().WhereIn("id", articleIDs(articles)).Update(r, db.Values{"category_id": form.CategoryID}); err != nil {
		return web.Fail(err)
	}
	for _, article := range articles {
		article.CategoryID = form.CategoryID
		events.Publish(r, Updated{Article: article})
	}

	i18n.Flash(r, "status", "Articles updated.")
	return web.Back()
}

// BulkDestroy moves the selected articles the user may change to the trash.
func BulkDestroy(r *web.Request) *web.Response {
	form, err := r.Validate[BulkIDs]()
	if err != nil {
		return web.Fail(err)
	}
	articles, err := actionable(r).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(articles) == 0 {
		i18n.Flash(r, "error", "No matching articles to delete.")
		return web.Back()
	}

	for i := range articles {
		if err := trash(r, &articles[i]); err != nil {
			return web.Fail(err)
		}
	}

	i18n.Flash(r, "status", "Articles moved to trash.")
	return web.Back()
}

// actionable limits a bulk change to live articles the user owns, or to every
// live article their data scope covers for someone who may manage them all.
func actionable(r *web.Request) *model.Builder[Article] {
	q := model.Query[Article]().Scope(softdelete.Alive[Article]).Scope(authz.Visible[Article](r, "user_id"))
	if authz.Can(r, ManageAll) {
		return q
	}
	userID, err := authz.AuthorID(r)
	if err != nil {
		return q.Where("id", "=", 0)
	}
	return q.Where("user_id", "=", userID)
}

func articleIDs(articles []Article) []int64 {
	ids := make([]int64, len(articles))
	for i, article := range articles {
		ids[i] = article.ID
	}
	return ids
}
