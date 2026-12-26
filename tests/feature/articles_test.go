package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/factory"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/listeners"
	"app/modules/articles"
)

var articleFactory = factory.New(func(fake *factory.Faker) articles.Article {
	return articles.Article{
		Title:     fake.Sentence(),
		Body:      new(fake.Paragraph()),
		Published: fake.Boolean(50),
	}
}).For(factories.User)

func TestAdminCanCreateArticle(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/articles", url.Values{
		"title":     {"Quality Base"},
		"body":      {"Phase 0 article"},
		"published": {"true"},
	}).AssertRedirect("/admin/articles")

	client.AssertDatabaseHas("articles", db.Values{"title": "Quality Base"})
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

	mine := client.Create(articleFactory.For(editor))
	as.Put(articlePath(mine), url.Values{"title": {"My post"}}).AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": mine.ID, "title": "My post"})
}

func TestAdminChangesAnyonesArticle(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	theirs := client.Create(articleFactory)

	client.ActingAs(&admin).Get("/admin/articles").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("manage_all", true) })
	client.ActingAs(&admin).Delete(articlePath(theirs)).AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": theirs.ID})
	client.AssertDatabaseMissing("articles", db.Values{"id": theirs.ID, "deleted_at": nil})
}

func TestArticleTrashRestoreAndForceDelete(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	article := client.Create(articleFactory)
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
	article := client.Create(articleFactory)
	dispatched := eventtest.New(client, eventtest.Only(articles.Created{}, articles.Updated{}, articles.Deleted{}))
	as := client.ActingAs(&admin)

	as.Post("/admin/articles", url.Values{"title": {"Evented"}}).AssertRedirect("/admin/articles")
	as.Put(articlePath(article), url.Values{"title": {"Renamed"}}).AssertRedirect("/admin/articles")
	as.Delete(articlePath(article)).AssertRedirect("/admin/articles")

	dispatched.AssertDispatched(func(e articles.Created) bool { return e.Article.Title == "Evented" })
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

	article := articles.Article{ID: 7, Title: "Hooked"}
	if err := listeners.DeliverWebhooks(client.Context(), articles.Updated{Article: article}); err != nil {
		t.Fatal(err)
	}
	if err := listeners.DeliverWebhooks(client.Context(), articles.Created{Article: article}); err != nil {
		t.Fatal(err)
	}

	queued.AssertPushedTimes[jobs.DeliverWebhook](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.DeliverWebhook]) bool {
		return job.Job.Event == "article.updated" && job.Job.Payload["title"] == "Hooked"
	})
}

func TestAdminBulkPublishesAndTrashesArticles(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	a := client.Create(articleFactory)
	b := client.Create(articleFactory)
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
	mine := client.Create(articleFactory.For(editor))
	theirs := client.Create(articleFactory)
	as := client.ActingAs(&editor).From("/admin/articles")

	as.PostJSON("/admin/articles/bulk-publish", map[string]any{"ids": []int64{mine.ID, theirs.ID}, "published": !theirs.Published}).
		AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("articles", db.Values{"id": mine.ID, "published": !theirs.Published})
	client.AssertDatabaseHas("articles", db.Values{"id": theirs.ID, "published": theirs.Published})

	as.PostJSON("/admin/articles/bulk-publish", map[string]any{"ids": []int64{theirs.ID}, "published": true}).
		AssertFlash("error", "No matching articles to update.")
	as.PostJSON("/admin/articles/bulk-destroy", map[string]any{"ids": []int64{mine.ID}}).AssertForbidden()
}

func TestArticlePublishTime(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	find := func(title string) articles.Article {
		t.Helper()
		a, err := model.Query[articles.Article]().Where("title", "=", title).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	save := func(a articles.Article, body map[string]any) articles.Article {
		t.Helper()
		body["title"] = a.Title
		as.PutJSON(articlePath(a), body).AssertRedirect("/admin/articles")
		return find(a.Title)
	}

	as.PostJSON("/admin/articles", map[string]any{"title": "Draft"}).AssertRedirect("/admin/articles")
	draft := find("Draft")
	if draft.PublishedAt != nil {
		t.Fatalf("a draft has publish time %v", draft.PublishedAt)
	}
	first := save(draft, map[string]any{"published": true}).PublishedAt
	if first == nil {
		t.Fatal("publishing sets no publish time")
	}
	client.Travel(time.Hour)
	save(draft, map[string]any{"published": false})
	if again := save(draft, map[string]any{"published": true}).PublishedAt; !again.Equal(*first) {
		t.Errorf("publishing again moved %v to %v", first, again)
	}
	if got := save(draft, map[string]any{"published": true, "published_at": "2020-05-01T10:00:00+08:00"}).PublishedAt; !got.Equal(time.Date(2020, 5, 1, 2, 0, 0, 0, time.UTC)) {
		t.Errorf("publish time = %v", got)
	}
	as.PutJSON(articlePath(draft), map[string]any{"title": "Draft", "published": true, "published_at": time.Now().Add(24 * time.Hour).Format(time.RFC3339)}).
		AssertInvalid("published_at")

	as.PostJSON("/admin/articles", map[string]any{"title": "Second"}).AssertRedirect("/admin/articles")
	as.PostJSON("/admin/articles/bulk-publish", map[string]any{"ids": []int64{draft.ID, find("Second").ID}, "published": true}).AssertFlash("status", "Articles updated.")
	if find("Second").PublishedAt == nil || find("Draft").PublishedAt.Year() != 2020 {
		t.Error("bulk publishing dates only articles without a publish time")
	}
}
