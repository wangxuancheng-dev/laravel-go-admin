package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/factory"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/listeners"
	"app/modules/articles"
)

func TestAdminCanCreateArticle(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/articles", url.Values{
		"title":     {"Quality Base"},
		"slug":      {"quality-base"},
		"body":      {"Phase 0 article"},
		"published": {"true"},
	}).AssertRedirect("/admin/articles")

	client.AssertDatabaseHas("articles", db.Values{"title": "Quality Base", "slug": "quality-base"})
}

func TestArticlesIndexFilters(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Get("/admin/articles?q=hello&published=1").AssertOK().AssertInertia("admin/articles/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "hello")
			props.Equals("published", "1")
		})
}

func TestArticleSlugMustBeUnique(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/articles", url.Values{
		"title": {"Hello again"},
		"slug":  {"hello-laravel-go-admin"},
	}).AssertInvalid("slug")
}

func TestArticleKeepsItsOwnSlugOnUpdate(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/articles/1", url.Values{
		"title": {"Hello Laravel Go Admin"},
		"slug":  {"hello-laravel-go-admin"},
	}).AssertRedirect("/admin/articles")
}

func TestArticleSlugMustBeLowercaseWords(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/articles", url.Values{"title": {"你好"}}).AssertInvalid("slug")
	client.ActingAs(&admin).Post("/admin/articles", url.Values{"title": {"你好"}, "slug": {"ni hao"}}).AssertInvalid("slug")
}

func TestEditorCannotDeleteArticles(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Get("/admin/articles").AssertOK().AssertInertia("admin/articles/Index")
	client.ActingAs(&editor).Delete("/admin/articles/1").AssertForbidden()
}

func TestEditorChangesOnlyTheirOwnArticles(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")
	as := client.ActingAs(&editor)

	as.Get("/admin/articles").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("manage_all", false) })
	as.Get("/admin/articles/1/edit").AssertForbidden()
	as.Put("/admin/articles/1", url.Values{"title": {"Taken over"}}).AssertForbidden()

	mine := client.Create(factories.Article.For(editor))
	as.Put(articlePath(mine), url.Values{"title": {"My post"}, "slug": {"my-post"}}).AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": mine.ID, "title": "My post"})
}

func TestAdminChangesAnyonesArticle(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	theirs := client.Create(factories.Article)

	client.ActingAs(&admin).Get("/admin/articles").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("manage_all", true) })
	client.ActingAs(&admin).Delete(articlePath(theirs)).AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": theirs.ID})
	client.AssertDatabaseMissing("articles", db.Values{"id": theirs.ID, "deleted_at": nil})
}

func TestSoftDeletedArticleSlugCanBeReused(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	article := client.Create(factories.Article.State(func(_ *factory.Faker, a *articles.Article) {
		a.Slug = "reusable-slug"
	}))

	client.ActingAs(&admin).Delete(articlePath(article)).AssertRedirect("/admin/articles")
	client.ActingAs(&admin).Post("/admin/articles", url.Values{
		"title": {"Reused"},
		"slug":  {"reusable-slug"},
	}).AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("articles", db.Values{"slug": "reusable-slug", "title": "Reused"})
}

func TestArticleTrashRestoreAndForceDelete(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	article := client.Create(factories.Article)
	path := articlePath(article)

	client.ActingAs(&admin).Delete(path).AssertRedirect("/admin/articles")
	client.ActingAs(&admin).Get("/admin/articles?trash=1").AssertOK().AssertProp("trash", true)
	client.ActingAs(&admin).Post(path+"/restore", url.Values{}).AssertRedirect("/admin/articles?trash=1")
	client.AssertDatabaseHas("articles", db.Values{"id": article.ID, "deleted_at": nil})

	client.ActingAs(&admin).Delete(path).AssertRedirect("/admin/articles")
	client.ActingAs(&admin).Delete(path + "/force").AssertRedirect("/admin/articles?trash=1")
	client.AssertDatabaseMissing("articles", db.Values{"id": article.ID})
}

func articlePath(article articles.Article) string {
	return "/admin/articles/" + strconv.FormatInt(article.ID, 10)
}

func TestArticleChangesPublishDomainEvents(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	article := client.Create(factories.Article)
	dispatched := eventtest.New(client, eventtest.Only(articles.Created{}, articles.Updated{}, articles.Deleted{}))
	as := client.ActingAs(&admin)

	as.Post("/admin/articles", url.Values{"title": {"Evented"}, "slug": {"evented"}}).AssertRedirect("/admin/articles")
	as.Put(articlePath(article), url.Values{"title": {"Renamed"}, "slug": {"renamed"}}).AssertRedirect("/admin/articles")
	as.Delete(articlePath(article)).AssertRedirect("/admin/articles")

	dispatched.AssertDispatched(func(e articles.Created) bool { return e.Article.Slug == "evented" })
	dispatched.AssertDispatched(func(e articles.Updated) bool { return e.Article.ID == article.ID && e.Article.Title == "Renamed" })
	dispatched.AssertDispatched(func(e articles.Deleted) bool { return e.Article.ID == article.ID })
}

func TestArticleEventsQueueWebhookDeliveries(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	queued := queuetest.New(client)
	if _, _, err := actions.CreateWebhook(client.Context(), "https://example.com/hooks", "article.updated"); err != nil {
		t.Fatal(err)
	}

	article := articles.Article{ID: 7, Title: "Hooked", Slug: "hooked"}
	if err := listeners.DeliverWebhooks(client.Context(), articles.Updated{Article: article}); err != nil {
		t.Fatal(err)
	}
	if err := listeners.DeliverWebhooks(client.Context(), articles.Created{Article: article}); err != nil {
		t.Fatal(err)
	}

	queued.AssertPushedTimes[jobs.DeliverWebhook](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.DeliverWebhook]) bool {
		return job.Job.Event == "article.updated" && job.Job.Payload["slug"] == "hooked"
	})
}

func TestAdminBulkPublishesAndTrashesArticles(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	a := client.Create(factories.Article)
	b := client.Create(factories.Article)
	as := client.ActingAs(&admin).From("/admin/articles?q=x")

	as.PostJSON("/admin/articles/bulk-publish", map[string]any{"ids": []int64{a.ID, b.ID}, "published": false}).
		AssertRedirect("/admin/articles?q=x").
		AssertFlash("status", "Articles updated.")
	client.AssertDatabaseHas("articles", db.Values{"id": a.ID, "published": false})
	client.AssertDatabaseHas("articles", db.Values{"id": b.ID, "published": false})

	as.PostJSON("/admin/articles/bulk-destroy", map[string]any{"ids": []int64{a.ID, b.ID}}).AssertRedirect("/admin/articles?q=x")
	client.AssertDatabaseMissing("articles", db.Values{"id": a.ID, "deleted_at": nil})
	client.AssertDatabaseMissing("articles", db.Values{"id": b.ID, "deleted_at": nil})
}

func TestEditorBulkPublishesOnlyTheirOwnArticles(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")
	mine := client.Create(factories.Article.For(editor))
	theirs := client.Create(factories.Article)
	as := client.ActingAs(&editor).From("/admin/articles")

	as.PostJSON("/admin/articles/bulk-publish", map[string]any{"ids": []int64{mine.ID, theirs.ID}, "published": !theirs.Published}).
		AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": mine.ID, "published": !theirs.Published})
	client.AssertDatabaseHas("articles", db.Values{"id": theirs.ID, "published": theirs.Published})

	as.PostJSON("/admin/articles/bulk-publish", map[string]any{"ids": []int64{theirs.ID}, "published": true}).
		AssertFlash("error", "No matching articles to update.")
	as.PostJSON("/admin/articles/bulk-destroy", map[string]any{"ids": []int64{mine.ID}}).AssertForbidden()
}
