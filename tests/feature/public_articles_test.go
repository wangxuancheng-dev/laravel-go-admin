package feature_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
	"app/modules/articles"
	"app/modules/settings"
)

func TestVisitorsReadPublishedArticles(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Put(ctx, settings.KeySiteName, "Acme"); err != nil {
		t.Fatal(err)
	}
	guest := client.NewBrowser()
	guest.Get(acmeURL+"/").AssertProp("articles_page", false)

	news, drafts := articles.ArticleCategory{Name: "News", Slug: "news"}, articles.ArticleCategory{Name: "Secret plans", Slug: "secret"}
	create(t, ctx, &news)
	create(t, ctx, &drafts)
	author, err := model.Query[models.User]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	body := "# Launch\n\nWe **shipped** [it](https://example.com). ![x](/admin/media/7/file) ![y](/storage/y.png)"
	create(t, ctx, &articles.Article{UserID: author.ID, Title: "We launched", Slug: "we-launched", Body: &body, Published: true, CategoryID: &news.ID})
	create(t, ctx, &articles.Article{UserID: author.ID, Title: "Unfinished", Slug: "unfinished", Body: &body, CategoryID: &drafts.ID})

	guest.Get(acmeURL+"/").AssertProp("articles_page", true).AssertTitle("Acme")
	guest.Get(acmeURL+"/articles").AssertOK().AssertInertia("public/articles/Index").
		AssertPropCount("articles.data", 1).AssertPropCount("categories", 1).
		AssertProp("articles.data.0.title", "We launched").
		AssertDontSee(author.Email).AssertDontSee("Unfinished").AssertDontSee("Secret plans")
	guest.Get(acmeURL+"/articles?category=news").AssertPropCount("articles.data", 1).AssertTitle("News · Acme").
		AssertSee(`rel="canonical" href="` + acmeURL + `/articles?category=news">`)
	guest.Get(acmeURL + "/articles?category=secret").AssertNotFound()
	guest.Get(acmeURL + "/articles/unfinished").AssertNotFound()

	show := guest.Get(acmeURL+"/articles/we-launched").AssertOK().AssertInertia("public/articles/Show").
		AssertTitle("We launched · Acme").AssertMeta("description", "Launch We shipped it.").
		AssertDontSee(author.Email)
	if got := show.Prop[string]("body"); strings.Contains(got, "/admin/media/") || !strings.Contains(got, "/storage/y.png") {
		t.Errorf("body = %q", got)
	}

	create(t, ctx, &articles.Article{UserID: author.ID, Title: "Terms", Slug: "terms", Body: &body, Published: true, Unlisted: true,
		SeoTitle: "Terms of use", SeoDescription: "What you agree to."})
	create(t, ctx, &articles.Article{UserID: author.ID, Title: "Staff party", Slug: "party", Published: true, HideFromSearch: true})
	guest.Get(acmeURL+"/articles").AssertPropCount("articles.data", 2).AssertDontSee("Terms")
	guest.Get(acmeURL+"/articles/terms").AssertOK().AssertTitle("Terms of use · Acme").
		AssertMeta("description", "What you agree to.").AssertProp("article.title", "Terms")

	// Nothing is offered to search engines until the workspace allows it.
	guest.Get(acmeURL + "/sitemap.xml").AssertNotFound()
	guest.Get(acmeURL + "/robots.txt").AssertOK().AssertDontSee("Sitemap")
	if err := settings.Put(ctx, settings.KeySearchIndexing, "1"); err != nil {
		t.Fatal(err)
	}
	guest.Get(acmeURL + "/robots.txt").AssertOK().AssertSee("Sitemap: " + acmeURL + "/sitemap.xml")
	guest.Get(acmeURL+"/sitemap.xml").AssertOK().AssertHeader("Content-Type", "application/xml; charset=utf-8").
		AssertSee("<loc>" + acmeURL + "/articles/we-launched</loc>").AssertDontSee("unfinished")
	guest.Get(acmeURL + "/sitemap.xml").AssertDontSee("terms").AssertDontSee("party")
	guest.Get(acmeURL+"/articles/party").AssertOK().AssertHeader("X-Robots-Tag", "noindex")

	// A crawler asks for no language, so it reads the workspace's.
	if err := settings.Put(ctx, settings.KeyDefaultLocale, "zh"); err != nil {
		t.Fatal(err)
	}
	client.NewBrowser().Get(acmeURL+"/articles").AssertProp("locale", "zh").AssertTitle("文章 · Acme")
	client.NewBrowser().WithHeader("Accept-Language", "en").Get(acmeURL+"/articles").AssertProp("locale", "en")
	guest.Get(platformURL + "/sitemap.xml").AssertNotFound()
	guest.Get(platformURL + "/robots.txt").AssertOK().AssertDontSee("Sitemap")

	// Every host names the workspace's own domain, and one kept for visitors before that.
	acmeDomain(t, client, tenant, "acme.example", "")
	guest.Get(acmeURL + "/sitemap.xml").AssertSee("<loc>http://acme.example/articles/we-launched</loc>")
	acmeDomain(t, client, tenant, "www.acme.example", models.DomainPublic)
	guest.Get("http://acme.example/articles/we-launched").
		AssertSee(`rel="canonical" href="http://www.acme.example/articles/we-launched">`)
	acmeDomain(t, client, tenant, "admin.acme.example", models.DomainConsole)
	guest.Get("http://admin.acme.example/sitemap.xml").AssertNotFound()
	guest.Get("http://admin.acme.example/articles").AssertNotFound()
}

func create[T any](t *testing.T, ctx context.Context, row *T) {
	t.Helper()
	if err := model.Create(ctx, row); err != nil {
		t.Fatal(err)
	}
}
