package articles

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/softdelete"
	"app/modules/media"
)

// APIQuery narrows the API's article list.
type APIQuery struct {
	// Category is a category's slug.
	Category string `json:"category"`
}

func (q *APIQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Category, rule.Max(100)))
}

func APIIndex(r *web.Request) *web.Response {
	q, err := r.Query[APIQuery]()
	if err != nil {
		return web.Fail(err)
	}
	articles, err := listArticles(r, IndexQuery{categorySlug: q.Category}).CursorPaginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(articles.WithQueryString().Map(func(article Article) apiArticle { return presentAPI(r, article) }))
}

func APIShow(r *web.Request) *web.Response {
	article, err := model.Query[Article]().Scope(softdelete.Alive[Article]).
		Scope(authz.Visible[Article](r, "user_id")).FromRoute(r, "article")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &article, "user", "category"); err != nil {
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

// apiArticle is an article as API readers get it.
type apiArticle struct {
	Article
	// Images gives the size of each image the body shows, found by its URL
	// there, for width/height and srcset attributes.
	Images []media.BodyImage `json:"images"`
}

// presentAPI rewrites media:{id} refs to the current public URL for readers,
// or to watermarked copies when the article asks for them.
func presentAPI(r *web.Request, article Article) apiArticle {
	if article.Body == nil {
		return apiArticle{Article: article, Images: []media.BodyImage{}}
	}
	resolved, images := media.ResolveBody(r, *article.Body, article.WatermarkImages)
	article.Body = &resolved
	return apiArticle{Article: article, Images: images}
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
