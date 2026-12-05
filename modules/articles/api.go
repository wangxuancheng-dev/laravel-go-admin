package articles

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/softdelete"
	"app/modules/media"
)

func APIIndex(r *web.Request) *web.Response {
	articles, err := listArticles(r, IndexQuery{}).CursorPaginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(articles.WithQueryString().Map(func(article Article) Article { return presentAPI(r, article) }))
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

	article, err := create(r, authorID, &form)
	if err != nil {
		return web.Fail(err)
	}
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

	if err := update(r, &article, &form); err != nil {
		return web.Fail(err)
	}
	return web.JSON(presentAPI(r, article))
}

// presentAPI rewrites media:{id} refs to the current public URL for readers,
// or to watermarked copies when the article asks for them.
func presentAPI(r *web.Request, article Article) Article {
	if article.Body == nil {
		return article
	}
	resolved := media.ResolveBody(r, *article.Body, article.WatermarkImages)
	article.Body = &resolved
	return article
}

func APIDestroy(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := trash(r, &article); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
