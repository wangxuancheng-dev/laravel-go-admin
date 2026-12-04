package articles

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/softdelete"
	"app/jobs"
)

func APIIndex(r *web.Request) *web.Response {
	articles, err := model.Query[Article]().Scope(softdelete.Alive[Article]).With("user").OrderByDesc("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(articles)
}

func APIShow(r *web.Request) *web.Response {
	article, err := model.Query[Article]().Scope(softdelete.Alive[Article]).FromRoute(r, "article")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &article, "user"); err != nil {
		return web.Fail(err)
	}
	return web.JSON(article)
}

func APIStore(r *web.Request) *web.Response {
	form, err := r.Validate[ArticleForm]()
	if err != nil {
		return web.Fail(err)
	}
	authorID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}

	article := Article{UserID: authorID}
	form.fill(&article)
	if err := model.Create(r, &article); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "article.created", map[string]any{
		"id": article.ID, "title": article.Title, "slug": article.Slug,
	})
	return web.Created(article)
}

func APIUpdate(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}

	form := ArticleForm{articleID: article.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	form.fill(&article)
	if err := model.Save(r, &article); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "article.updated", map[string]any{
		"id": article.ID, "title": article.Title, "slug": article.Slug,
	})
	return web.JSON(article)
}

func APIDestroy(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	id, title, slug := article.ID, article.Title, article.Slug
	if err := softdelete.Delete(r, &article); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "article.deleted", map[string]any{
		"id": id, "title": title, "slug": slug,
	})
	return web.NoContent()
}
