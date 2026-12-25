package middleware

import (
	"go.laravel.com/web"

	"app/modules/settings"
)

// NoIndex keeps the consoles, and visitors' payment and account pages, out of
// search engines.
// robots.txt would not: a crawler told not to fetch a page never sees that it
// must not be listed, and the file would tell everyone where the console is.
type NoIndex struct{}

func (NoIndex) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res != nil {
		res.Header.Set("X-Robots-Tag", "noindex, nofollow")
	}
	return res
}

// SearchIndexing keeps visitors' pages out of search engines too, until their
// workspace lets them be listed (settings.KeySearchIndexing).
type SearchIndexing struct{}

func (SearchIndexing) Handle(r *web.Request, next web.Next) *web.Response {
	if settings.SearchIndexing(r) {
		return next(r)
	}
	return NoIndex{}.Handle(r, next)
}
