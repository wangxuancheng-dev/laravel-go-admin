package articles

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/events"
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
		inertia.Flash(r, "error", "No matching articles to update.")
		return web.Back()
	}

	if _, err := model.Query[Article]().WhereIn("id", articleIDs(articles)).Update(r, db.Values{"published": form.Published}); err != nil {
		return web.Fail(err)
	}
	for _, article := range articles {
		article.Published = form.Published
		events.Publish(r, Updated{Article: article})
	}

	inertia.Flash(r, "status", "Articles updated.")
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
		inertia.Flash(r, "error", "No matching articles to delete.")
		return web.Back()
	}

	for i := range articles {
		if err := softdelete.Delete(r, &articles[i]); err != nil {
			return web.Fail(err)
		}
		events.Publish(r, Deleted{Article: articles[i]})
	}

	inertia.Flash(r, "status", "Articles moved to trash.")
	return web.Back()
}

// actionable limits a bulk change to live articles the user owns, or to every
// live article for someone who may manage them all.
func actionable(r *web.Request) *model.Builder[Article] {
	q := model.Query[Article]().Scope(softdelete.Alive[Article])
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
