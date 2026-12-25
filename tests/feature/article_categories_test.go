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

	as.Post("/admin/article-categories", url.Values{"name": {"News"}}).AssertOK()
	as.Post("/admin/article-categories", url.Values{"name": {"Guides"}}).AssertOK()
	as.Post("/admin/article-categories", url.Values{"name": {"News"}}).AssertInvalid("name")
	category := func(name string) articles.ArticleCategory {
		t.Helper()
		c, err := model.Query[articles.ArticleCategory]().Where("name", "=", name).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	news, guides := category("News"), category("Guides")
	if news.Position != 1 || guides.Position != 2 {
		t.Fatalf("positions %d, %d: new categories go last", news.Position, guides.Position)
	}

	as.Post("/admin/articles", url.Values{
		"title": {"Launch"}, "body": {""}, "published": {"1"}, "category_id": {strconv.FormatInt(news.ID, 10)},
	}).AssertRedirect("/admin/articles")
	as.Post("/admin/articles", url.Values{"title": {"Loose"}, "body": {""}, "published": {"1"}}).AssertRedirect("/admin/articles")
	as.Post("/admin/articles", url.Values{"title": {"Bad"}, "category_id": {"999"}}).AssertInvalid("category_id")
	article := func(title string) articles.Article {
		t.Helper()
		a, err := model.Query[articles.Article]().Where("title", "=", title).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	launch, loose := article("Launch"), article("Loose")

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
		AssertJSONPath("data.0.name", "Guides").
		AssertJSONPath("data.0.articles_count", float64(1)).
		AssertJSONPath("data.1.name", "News")
	api.GetJSON("/api/v1/articles?category="+strconv.FormatInt(guides.ID, 10)).AssertOK().
		AssertJSONPath("data.0.title", "Loose").
		AssertJSONPath("data.0.category.name", "Guides").
		AssertJSONCount("data", 1)

	as.Put("/admin/article-categories/"+strconv.FormatInt(news.ID, 10), url.Values{"name": {"Updates"}}).AssertOK()
	client.AssertDatabaseHas("article_categories", db.Values{"id": news.ID, "name": "Updates"})

	as.Delete("/admin/article-categories/" + strconv.FormatInt(news.ID, 10)).AssertOK()
	client.AssertDatabaseMissing("article_categories", db.Values{"id": news.ID})
	client.AssertDatabaseHas("articles", db.Values{"id": launch.ID, "category_id": nil})

	editor := userWith(t, client, "writer@example.com", "articles.view", "articles.create", "articles.update")
	client.ActingAs(&editor).Post("/admin/article-categories", url.Values{"name": {"Mine"}}).AssertForbidden()
}
