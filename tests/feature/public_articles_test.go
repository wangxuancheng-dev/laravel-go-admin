package feature_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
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

	news, drafts := articles.ArticleCategory{Name: "News"}, articles.ArticleCategory{Name: "Secret plans"}
	create(t, ctx, &news)
	create(t, ctx, &drafts)
	author, err := model.Query[models.User]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	body := "# Launch\n\nWe **shipped** [it](https://example.com). ![x](/admin/media/7/file) ![Our team](/storage/y.png)"
	launched := create(t, ctx, &articles.Article{UserID: author.ID, Title: "We launched", Body: &body, Published: true, CategoryID: &news.ID})
	unfinished := create(t, ctx, &articles.Article{UserID: author.ID, Title: "Unfinished", Body: &body, CategoryID: &drafts.ID})

	guest.Get(acmeURL+"/").AssertProp("articles_page", true).AssertTitle("Acme")
	guest.Get(acmeURL + "/").AssertMetaMissing("description").AssertMetaMissing("og:image")
	if err := settings.Put(ctx, settings.KeySiteDescription, "All about Acme."); err != nil {
		t.Fatal(err)
	}
	guest.Get(acmeURL+"/").AssertMeta("description", "All about Acme.")
	guest.Get(acmeURL+"/articles").AssertMeta("description", "All about Acme.").AssertOK().AssertInertia("public/articles/Index").
		AssertPropCount("articles.data", 1).AssertPropCount("categories", 1).
		AssertProp("articles.data.0.title", "We launched").
		AssertDontSee(author.Email).AssertDontSee("Unfinished").AssertDontSee("Secret plans")
	guest.Get(acmeURL+"/articles?category="+id(news.ID)).AssertPropCount("articles.data", 1).AssertTitle("News · Acme").
		AssertSee(`rel="canonical" href="` + acmeURL + `/articles?category=` + id(news.ID) + `">`)
	guest.Get(acmeURL + "/articles?category=" + id(drafts.ID)).AssertNotFound()
	guest.Get(acmeURL + "/articles?page=2").AssertNotFound()
	guest.Get(acmeURL + "/articles?category=nope").AssertNotFound()
	guest.Get(acmeURL + "/articles/" + id(unfinished.ID)).AssertNotFound()
	guest.Get(acmeURL + "/articles/nope").AssertNotFound()

	show := guest.Get(acmeURL+"/articles/"+id(launched.ID)).AssertOK().AssertInertia("public/articles/Show").
		AssertTitle("We launched · Acme").AssertMeta("description", "Launch We shipped it.").
		AssertMeta("og:image", acmeURL+"/storage/y.png").AssertMeta("og:image:alt", "Our team").AssertMeta("twitter:card", "summary_large_image").
		AssertSee(`"@type":"Article"`).AssertSee(`"datePublished":"`).
		AssertDontSee(author.Email)
	if got := show.Prop[string]("body"); strings.Contains(got, "/admin/media/") || !strings.Contains(got, "/storage/y.png") {
		t.Errorf("body = %q", got)
	}

	terms := create(t, ctx, &articles.Article{UserID: author.ID, Title: "Terms", Body: &body, Published: true, Unlisted: true,
		SeoTitle: "Terms of use", SeoDescription: "What you agree to."})
	party := create(t, ctx, &articles.Article{UserID: author.ID, Title: "Staff party", Published: true, HideFromSearch: true})
	guest.Get(acmeURL+"/articles").AssertPropCount("articles.data", 2).AssertDontSee("Terms")
	guest.Get(acmeURL+"/").AssertPropCount("latest_articles", 2).AssertDontSee("Terms").AssertDontSee("Unfinished")
	guest.Get(acmeURL+"/articles/"+id(terms.ID)).AssertOK().AssertTitle("Terms of use · Acme").
		AssertMeta("description", "What you agree to.").AssertProp("article.title", "Terms")

	// Moving an article's publish time back moves it down the list.
	old := launched.PublishedAt.AddDate(-1, 0, 0)
	if err := model.Update(ctx, party, db.Values{"published_at": old}); err != nil {
		t.Fatal(err)
	}
	guest.Get(acmeURL+"/articles").AssertProp("articles.data.0.title", "We launched").AssertProp("articles.data.1.title", "Staff party")

	// Nothing is offered to search engines until the workspace allows it.
	guest.Get(acmeURL + "/sitemap.xml").AssertNotFound()
	guest.Get(acmeURL + "/robots.txt").AssertOK().AssertDontSee("Sitemap")
	if err := settings.Put(ctx, settings.KeySearchIndexing, "1"); err != nil {
		t.Fatal(err)
	}
	guest.Get(acmeURL + "/robots.txt").AssertOK().AssertSee("Sitemap: " + acmeURL + "/sitemap.xml")
	guest.Get(acmeURL+"/sitemap.xml").AssertOK().AssertHeader("Content-Type", "application/xml; charset=utf-8").
		AssertSee("<loc>" + acmeURL + "/articles/" + id(launched.ID) + "</loc>").AssertDontSee("/articles/" + id(unfinished.ID) + "<")
	guest.Get(acmeURL + "/sitemap.xml").AssertDontSee("/articles/" + id(terms.ID) + "<").AssertDontSee("/articles/" + id(party.ID) + "<")
	guest.Get(acmeURL+"/articles/"+id(party.ID)).AssertOK().AssertHeader("X-Robots-Tag", "noindex")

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
	guest.Get(acmeURL + "/sitemap.xml").AssertSee("<loc>http://acme.example/articles/" + id(launched.ID) + "</loc>")
	acmeDomain(t, client, tenant, "www.acme.example", models.DomainPublic)
	guest.Get("http://acme.example/articles/" + id(launched.ID)).
		AssertSee(`rel="canonical" href="http://www.acme.example/articles/` + id(launched.ID) + `">`)
	acmeDomain(t, client, tenant, "admin.acme.example", models.DomainConsole)
	guest.Get("http://admin.acme.example/sitemap.xml").AssertNotFound()
	guest.Get("http://admin.acme.example/articles").AssertNotFound()
}

func create[T any](t *testing.T, ctx context.Context, row *T) *T {
	t.Helper()
	if err := model.Create(ctx, row); err != nil {
		t.Fatal(err)
	}
	return row
}

func id(n int64) string { return strconv.FormatInt(n, 10) }
