package feature_test

import (
	"net/url"
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/modules/articles"
)

func TestArticleCategories(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Post("/admin/article-categories", url.Values{"name": {"News"}, "slug": {"news"}}).AssertOK()
	as.Post("/admin/article-categories", url.Values{"name": {"Guides"}, "slug": {"guides"}}).AssertOK()
	as.Post("/admin/article-categories", url.Values{"name": {"News"}, "slug": {"other"}}).AssertInvalid("name")
	as.Post("/admin/article-categories", url.Values{"name": {"Other"}, "slug": {"guides"}}).AssertInvalid("slug")
	as.Post("/admin/article-categories", url.Values{"name": {"Other"}, "slug": {"Not a slug"}}).AssertInvalid("slug")
	category := func(slug string) articles.ArticleCategory {
		t.Helper()
		c, err := model.Query[articles.ArticleCategory]().Where("slug", "=", slug).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	news, guides := category("news"), category("guides")
	if news.Position != 1 || guides.Position != 2 {
		t.Fatalf("positions %d, %d: new categories go last", news.Position, guides.Position)
	}

	as.Post("/admin/articles", url.Values{
		"title": {"Launch"}, "slug": {"launch"}, "body": {""}, "published": {"1"}, "category_id": {strconv.FormatInt(news.ID, 10)},
	}).AssertRedirect("/admin/articles")
	as.Post("/admin/articles", url.Values{"title": {"Loose"}, "slug": {"loose"}, "body": {""}, "published": {"1"}}).AssertRedirect("/admin/articles")
	as.Post("/admin/articles", url.Values{"title": {"Bad"}, "slug": {"bad"}, "category_id": {"999"}}).AssertInvalid("category_id")
	article := func(slug string) articles.Article {
		t.Helper()
		a, err := model.Query[articles.Article]().Where("slug", "=", slug).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	launch, loose := article("launch"), article("loose")

	listed := func(query string) []string {
		t.Helper()
		var titles []string
		as.Get("/admin/articles?" + query).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("articles.data", func(rows []map[string]any) bool {
				for _, row := range rows {
					titles = append(titles, row["title"].(string))
				}
				return true
			}).Etc()
		})
		return titles
	}
	if got := listed("category=" + strconv.FormatInt(news.ID, 10)); len(got) != 1 || got[0] != "Launch" {
		t.Fatalf("news lists %v", got)
	}
	if got := listed("category=none"); !slices.Contains(got, "Loose") || slices.Contains(got, "Launch") {
		t.Fatalf("uncategorized lists %v", got)
	}

	as.PostJSON("/admin/articles/bulk-categorize", map[string]any{"ids": []int64{loose.ID}, "category_id": guides.ID}).AssertOK()
	client.AssertDatabaseHas("articles", db.Values{"id": loose.ID, "category_id": guides.ID})

	as.PutJSON("/admin/article-categories/order", map[string]any{"ids": []int64{guides.ID, news.ID}}).AssertOK()
	api := apiToken(t, client, "admin@example.com", "Admin123")
	api.GetJSON("/api/v1/article-categories").AssertOK().
		AssertJSONPath("data.0.slug", "guides").
		AssertJSONPath("data.0.articles_count", float64(1)).
		AssertJSONPath("data.1.slug", "news")
	api.GetJSON("/api/v1/articles?category=guides").AssertOK().
		AssertJSONPath("data.0.slug", "loose").
		AssertJSONPath("data.0.category.slug", "guides").
		AssertJSONCount("data", 1)

	as.Put("/admin/article-categories/"+strconv.FormatInt(news.ID, 10), url.Values{"name": {"Updates"}, "slug": {"updates"}}).AssertOK()
	client.AssertDatabaseHas("article_categories", db.Values{"id": news.ID, "name": "Updates", "slug": "updates"})

	as.Delete("/admin/article-categories/" + strconv.FormatInt(news.ID, 10)).AssertOK()
	client.AssertDatabaseMissing("article_categories", db.Values{"id": news.ID})
	client.AssertDatabaseHas("articles", db.Values{"id": launch.ID, "category_id": nil})

	editor := userWith(t, client, "writer@example.com", "articles.view", "articles.create", "articles.update")
	client.ActingAs(&editor).Post("/admin/article-categories", url.Values{"name": {"Mine"}, "slug": {"mine"}}).AssertForbidden()
}
