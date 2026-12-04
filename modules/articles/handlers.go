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
	"app/internal/queryutil"
	"app/internal/softdelete"
	"app/jobs"
)

type ArticleForm struct {
	Title     string `json:"title"`
	Slug      string `json:"slug" transform:"lowercase"`
	Body      string `json:"body"`
	Published bool   `json:"published"`
	articleID int64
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
	)
}

func (f *ArticleForm) fill(article *Article) {
	body := f.Body
	article.Title = f.Title
	article.Slug = f.Slug
	article.Body = &body
	article.Published = f.Published
}

type IndexQuery struct {
	Trash     bool   `json:"trash"`
	Q         string `json:"q"`
	Published string `json:"published"`
	Sort      string `json:"sort"`
	Dir       string `json:"dir"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Published, rule.In("", "1", "0", "true", "false")),
	)
}

var articleSortColumns = map[string]bool{
	"id": true, "title": true, "slug": true, "published": true, "updated_at": true,
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	sort, dir := normalizeArticleSort(q.Sort, q.Dir)
	scope := softdelete.Alive[Article]
	if q.Trash {
		scope = softdelete.OnlyTrashed[Article]
	}
	query := model.Query[Article]().Scope(scope).With("user")
	if term := strings.TrimSpace(q.Q); term != "" {
		pattern := "%" + queryutil.EscapeLike(term) + "%"
		query = query.WhereGroup(func(g *model.Builder[Article]) *model.Builder[Article] {
			return g.WhereLike("title", pattern, false).OrWhereLike("slug", pattern, false)
		})
	}
	switch strings.ToLower(strings.TrimSpace(q.Published)) {
	case "1", "true":
		query = query.Where("published", "=", true)
	case "0", "false":
		query = query.Where("published", "=", false)
	}
	if dir == "asc" {
		query = query.OrderBy(sort).OrderBy("id")
	} else {
		query = query.OrderByDesc(sort).OrderByDesc("id")
	}
	articles, err := query.Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/articles/Index", inertia.Props{
		"articles":   articles.WithQueryString(),
		"manage_all": authz.Can(r, ManageAll),
		"trash":      q.Trash,
		"q":          strings.TrimSpace(q.Q),
		"published":  normalizePublished(q.Published),
		"sort":       sort,
		"dir":        dir,
	})
}

func normalizeArticleSort(sort, dir string) (string, string) {
	if !articleSortColumns[sort] {
		return "id", "desc"
	}
	if strings.EqualFold(dir, "asc") {
		return sort, "asc"
	}
	return sort, "desc"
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
	return inertia.Render("admin/articles/Form", inertia.Props{"article": nil})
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

	article := Article{UserID: authorID}
	form.fill(&article)
	if err := model.Create(r, &article); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "article.created", map[string]any{
		"id": article.ID, "title": article.Title, "slug": article.Slug,
	})

	r.Session().Flash("status", "Article created.")
	return web.RedirectRoute("articles.index")
}

func Edit(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/articles/Form", inertia.Props{"article": article})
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

	form.fill(&article)
	if err := model.Save(r, &article); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "article.updated", map[string]any{
		"id": article.ID, "title": article.Title, "slug": article.Slug,
	})

	r.Session().Flash("status", "Article updated.")
	return web.RedirectRoute("articles.index")
}

func Destroy(r *web.Request) *web.Response {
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

	r.Session().Flash("status", "Article moved to trash.")
	return web.RedirectRoute("articles.index")
}

// owned loads the route's article for its author, or for someone who may
// manage every article. Service accounts skip ownership (route permission only).
func owned(r *web.Request) (Article, error) {
	article, err := model.Query[Article]().Scope(softdelete.Alive[Article]).FromRoute(r, "article")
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
