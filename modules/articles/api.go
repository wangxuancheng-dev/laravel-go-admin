package articles

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/events"
	"app/internal/queryutil"
	"app/internal/softdelete"
	"app/modules/media"
)

func APIIndex(r *web.Request) *web.Response {
	articles, err := model.Query[Article]().Scope(softdelete.Alive[Article]).With("user").OrderByDesc("id").Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(articles.Map(func(article Article) Article { return presentAPI(r, article) }))
}

func APIShow(r *web.Request) *web.Response {
	article, err := model.Query[Article]().Scope(softdelete.Alive[Article]).FromRoute(r, "article")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &article, "user"); err != nil {
		return web.Fail(err)
	}
	return web.JSON(presentAPI(r, article))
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
	if err := syncArticleMedia(r, article); err != nil {
		return web.Fail(err)
	}
	events.Publish(r, Created{Article: article})
	return web.Created(presentAPI(r, article))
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
	if err := syncArticleMedia(r, article); err != nil {
		return web.Fail(err)
	}
	events.Publish(r, Updated{Article: article})
	return web.JSON(presentAPI(r, article))
}

// presentAPI rewrites media:{id} refs to the current public URL for readers.
func presentAPI(r *web.Request, article Article) Article {
	if article.Body == nil {
		return article
	}
	resolved := media.ResolveBody(r, *article.Body)
	article.Body = &resolved
	return article
}

func APIDestroy(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Delete(r, &article); err != nil {
		return web.Fail(err)
	}
	events.Publish(r, Deleted{Article: article})
	return web.NoContent()
}
