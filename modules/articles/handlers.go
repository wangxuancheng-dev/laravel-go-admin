package articles

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/queryutil"
	"app/internal/softdelete"
	"app/modules/media"
)

type ArticleForm struct {
	Title           string `json:"title"`
	Slug            string `json:"slug" transform:"lowercase"`
	Body            string `json:"body"`
	Published       bool   `json:"published"`
	WatermarkImages bool   `json:"watermark_images"`
	SeoTitle        string `json:"seo_title"`
	SeoDescription  string `json:"seo_description"`
	HideFromSearch  bool   `json:"hide_from_search"`
	Unlisted        bool   `json:"unlisted"`
	CategoryID      *int64 `json:"category_id"`
	articleID       int64
}

func (f *ArticleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Slug,
			rule.Required,
			rule.Max(200),
			rule.Regex(`^[a-z0-9]+(-[a-z0-9]+)*$`),
			softdelete.Unique[Article]().Ignore(f.articleID),
		),
		rule.Field(&f.Body, rule.Max(20000)),
		rule.Field(&f.SeoTitle, rule.Max(200)),
		rule.Field(&f.SeoDescription, rule.Max(250)),
		rule.Field(&f.CategoryID, model.Exists[ArticleCategory]()),
	)
}

func (f *ArticleForm) fill(article *Article) {
	body := f.Body
	article.Title = f.Title
	article.Slug = f.Slug
	article.Body = &body
	article.Published = f.Published
	article.WatermarkImages = f.WatermarkImages
	article.SeoTitle = f.SeoTitle
	article.SeoDescription = f.SeoDescription
	article.HideFromSearch = f.HideFromSearch
	article.Unlisted = f.Unlisted
	article.CategoryID = f.CategoryID
}

type IndexQuery struct {
	Trash     bool   `json:"trash"`
	Q         string `json:"q"`
	Published string `json:"published"`
	// Category is a category id, "none" for uncategorized articles, or "" for all.
	Category string `json:"category"`
	// categorySlug narrows to the category with that slug, for API readers.
	categorySlug string
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Published, rule.In("", "1", "0", "true", "false")),
		rule.Field(&q.Category, rule.Max(20), rule.Regex(`^(|none|[0-9]+)$`)),
	)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	articles, err := listArticles(r, q).Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	categories, err := listCategories(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/articles/Index", inertia.Props{
		"articles":   articles.WithQueryString(),
		"manage_all": authz.Can(r, ManageAll),
		"trash":      q.Trash,
		"q":          strings.TrimSpace(q.Q),
		"published":  normalizePublished(q.Published),
		"category":   q.Category,
		"categories": categories,
	})
}

func listArticles(r *web.Request, q IndexQuery) *model.Builder[Article] {
	scope := softdelete.Alive[Article]
	if q.Trash {
		scope = softdelete.OnlyTrashed[Article]
	}
	query := model.Query[Article]().Scope(scope).Scope(authz.Visible[Article](r, "user_id")).
		With("user", "category").OrderByDesc("id")
	if term := strings.TrimSpace(q.Q); term != "" {
		query = queryutil.WhereStartsWith(r, query, term, "title", "slug")
	}
	switch strings.ToLower(strings.TrimSpace(q.Published)) {
	case "1", "true":
		query = query.Where("published", "=", true)
	case "0", "false":
		query = query.Where("published", "=", false)
	}
	switch {
	case q.categorySlug != "":
		query = query.HasWhere("category", func(c *model.Builder[ArticleCategory]) *model.Builder[ArticleCategory] {
			return c.Where("slug", "=", q.categorySlug)
		})
	case q.Category == "none":
		query = query.WhereNull("category_id")
	case q.Category != "":
		query = query.Where("category_id", "=", q.Category)
	}
	return query
}

func normalizePublished(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true":
		return "1"
	case "0", "false":
		return "0"
	default:
		return ""
	}
}

func Create(r *web.Request) *web.Response {
	categories, err := listCategories(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/articles/Form", inertia.Props{
		"article":    nil,
		"media_urls": map[string]string{},
		"categories": categories,
		"watermarks": media.Protected(r),
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ArticleForm]()
	if err != nil {
		return web.Fail(err)
	}
	authorID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}

	if _, err := create(r, authorID, &form); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Article created.")
	return web.RedirectRoute("articles.index")
}

func Edit(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	mediaURLs := map[string]string{}
	if article.Body != nil {
		mediaURLs, err = media.PublicURLsForBody(r, *article.Body)
		if err != nil {
			return web.Fail(err)
		}
	}
	categories, err := listCategories(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/articles/Form", inertia.Props{
		"article":    article,
		"media_urls": mediaURLs,
		"categories": categories,
		"watermarks": media.Protected(r),
	})
}

func Update(r *web.Request) *web.Response {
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

	i18n.Flash(r, "status", "Article updated.")
	return web.RedirectRoute("articles.index")
}

func Destroy(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := trash(r, &article); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Article moved to trash.")
	return web.RedirectRoute("articles.index")
}

// owned loads the route's article for its author, or for someone who may
// manage every article their data scope covers. Service accounts skip ownership (route permission only).
func owned(r *web.Request) (Article, error) {
	article, err := model.Query[Article]().Scope(softdelete.Alive[Article]).
		Scope(authz.Visible[Article](r, "user_id")).FromRoute(r, "article")
	if err != nil {
		return article, err
	}
	if err := authz.Owns(r, article.UserID, ManageAll); err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) {
			return article, err
		}
		return article, auth.Deny("You can only change your own articles.")
	}
	return article, nil
}
