package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/modules/articles"
)

func TestAdminCanCreateArticle(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/articles", url.Values{
		"title":     {"Quality Base"},
		"slug":      {"quality-base"},
		"body":      {"Phase 0 article"},
		"published": {"true"},
	}).AssertRedirect("/articles")

	client.AssertDatabaseHas("articles", db.Values{"title": "Quality Base", "slug": "quality-base"})
}

func TestArticlesIndexFiltersAndSorts(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Get("/articles?q=hello&published=1&sort=title&dir=asc").AssertOK().AssertInertia("admin/articles/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "hello")
			props.Equals("published", "1")
			props.Equals("sort", "title")
			props.Equals("dir", "asc")
		})
}

func TestArticleSlugMustBeUnique(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/articles", url.Values{
		"title": {"Hello again"},
		"slug":  {"hello-laravel-go-admin"},
	}).AssertInvalid("slug")
}

func TestArticleKeepsItsOwnSlugOnUpdate(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/articles/1", url.Values{
		"title": {"Hello Laravel Go Admin"},
		"slug":  {"hello-laravel-go-admin"},
	}).AssertRedirect("/articles")
}

func TestArticleSlugMustBeLowercaseWords(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/articles", url.Values{"title": {"你好"}}).AssertInvalid("slug")
	client.ActingAs(&admin).Post("/articles", url.Values{"title": {"你好"}, "slug": {"ni hao"}}).AssertInvalid("slug")
}

func TestEditorCannotDeleteArticles(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Get("/articles").AssertOK().AssertInertia("admin/articles/Index")
	client.ActingAs(&editor).Delete("/articles/1").AssertForbidden()
}

func TestEditorChangesOnlyTheirOwnArticles(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")
	as := client.ActingAs(&editor)

	as.Get("/articles").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("manage_all", false) })
	as.Get("/articles/1/edit").AssertForbidden()
	as.Put("/articles/1", url.Values{"title": {"Taken over"}}).AssertForbidden()

	mine := client.Create(factories.Article.For("user", editor))
	as.Put(articlePath(mine), url.Values{"title": {"My post"}, "slug": {"my-post"}}).AssertRedirect("/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": mine.ID, "title": "My post"})
}

func TestAdminChangesAnyonesArticle(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	theirs := client.Create(factories.Article)

	client.ActingAs(&admin).Get("/articles").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("manage_all", true) })
	client.ActingAs(&admin).Delete(articlePath(theirs)).AssertRedirect("/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": theirs.ID})
	client.AssertDatabaseMissing("articles", db.Values{"id": theirs.ID, "deleted_at": nil})
}

func TestSoftDeletedArticleSlugCanBeReused(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	article := client.Create(factories.Article.State(func(_ *factory.Faker, a *articles.Article) {
		a.Slug = "reusable-slug"
	}))

	client.ActingAs(&admin).Delete(articlePath(article)).AssertRedirect("/articles")
	client.ActingAs(&admin).Post("/articles", url.Values{
		"title": {"Reused"},
		"slug":  {"reusable-slug"},
	}).AssertRedirect("/articles")
	client.AssertDatabaseHas("articles", db.Values{"slug": "reusable-slug", "title": "Reused"})
}

func TestArticleTrashRestoreAndForceDelete(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	article := client.Create(factories.Article)
	path := articlePath(article)

	client.ActingAs(&admin).Delete(path).AssertRedirect("/articles")
	client.ActingAs(&admin).Get("/articles?trash=1").AssertOK().AssertProp("trash", true)
	client.ActingAs(&admin).Post(path+"/restore", url.Values{}).AssertRedirect("/articles?trash=1")
	client.AssertDatabaseHas("articles", db.Values{"id": article.ID, "deleted_at": nil})

	client.ActingAs(&admin).Delete(path).AssertRedirect("/articles")
	client.ActingAs(&admin).Delete(path + "/force").AssertRedirect("/articles?trash=1")
	client.AssertDatabaseMissing("articles", db.Values{"id": article.ID})
}

func articlePath(article articles.Article) string {
	return "/articles/" + strconv.FormatInt(article.ID, 10)
}
