package articles

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/models"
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
			model.Unique[Article]().Ignore(f.articleID),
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

func Index(r *web.Request) *web.Response {
	articles, err := model.Query[Article]().With("user").OrderByDesc("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/articles/Index", inertia.Props{
		"articles":   articles,
		"manage_all": authz.Can(r, ManageAll),
	})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("admin/articles/Form", inertia.Props{"article": nil})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ArticleForm]()
	if err != nil {
		return web.Fail(err)
	}

	article := Article{UserID: models.CurrentUser(r).ID}
	form.fill(&article)
	if err := model.Create(r, &article); err != nil {
		return web.Fail(err)
	}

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

	r.Session().Flash("status", "Article updated.")
	return web.RedirectRoute("articles.index")
}

func Destroy(r *web.Request) *web.Response {
	article, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &article); err != nil {
		return web.Fail(err)
	}

	r.Session().Flash("status", "Article deleted.")
	return web.RedirectRoute("articles.index")
}

// owned loads the route's article for its author, or for someone who may
// manage every article.
func owned(r *web.Request) (Article, error) {
	article, err := model.FromRoute[Article](r, "article")
	if err != nil {
		return article, err
	}
	if article.UserID != authz.User(r).ID && !authz.Can(r, ManageAll) {
		return article, auth.Deny("You can only change your own articles.")
	}
	return article, nil
}
