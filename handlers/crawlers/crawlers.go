// Package crawlers answers search engines: robots.txt and the sitemap.
package crawlers

import (
	"encoding/xml"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

// maxURLs is the most a sitemap may list.
// shortcut: one sitemap file; split it behind a sitemap index once a workspace has more pages than this.
const maxURLs = 50_000

// Robots names the workspace's sitemap once it may be listed. It never
// disallows: a crawler kept from a page can't see that it must not be listed
// (middleware.NoIndex).
func Robots(r *web.Request) *web.Response {
	body := "User-agent: *\nDisallow:\n"
	if listed(r) {
		body += "\nSitemap: " + tenancy.CanonicalURL(r, "/sitemap.xml") + "\n"
	}
	return web.Text(body)
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type urlSet struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

// Sitemap lists the home page and what each module adds (Console.Sitemap).
func Sitemap(r *web.Request) *web.Response {
	if !listed(r) {
		return web.Abort(http.StatusNotFound)
	}
	entries, err := module.Sitemap(r)
	if err != nil {
		return web.Fail(err)
	}
	set := urlSet{URLs: []sitemapURL{{Loc: tenancy.CanonicalURL(r, "/")}}}
	base := strings.TrimSuffix(set.URLs[0].Loc, "/")
	for _, entry := range entries[:min(len(entries), maxURLs-1)] {
		url := sitemapURL{Loc: base + entry.Path}
		if !entry.UpdatedAt.IsZero() {
			url.LastMod = entry.UpdatedAt.UTC().Format(time.RFC3339)
		}
		set.URLs = append(set.URLs, url)
	}
	body, err := xml.Marshal(set)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(xml.Header+string(body)).WithHeader("Content-Type", "application/xml; charset=utf-8")
}

// listed reports whether this host has pages for visitors that search engines may list.
func listed(r *web.Request) bool {
	return tenancy.Serves(r, models.DomainPublic) && settings.SearchIndexing(r)
}
