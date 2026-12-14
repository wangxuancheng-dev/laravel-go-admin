package queryutil

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/web"
)

// MaxOffsetRows caps how deep an offset-paginated list may go. Past it the
// database reads and throws away too many rows per request, so the console
// asks for a narrower filter instead. Ever-growing logs use cursor pages.
const MaxOffsetRows = 10_000

// Page reads the requested page of size rows, clamped so that its offset stays
// within MaxOffsetRows.
func Page(r *web.Request, size int) pagination.Page {
	page := r.Page(size)
	if last := max(MaxOffsetRows/size, 1); page.Number > last {
		page.Number = last
	}
	return page
}

// CursorTotal is a cursor list's match count as a deferred prop. Counting
// reads every matching row, so the first page counts and the browser keeps
// the number for later pages of the same query string; any other filter is
// another key and counts again. name keeps lists apart, such as "orders".
func CursorTotal(r *web.Request, name string, count func(context.Context) (int, error)) *inertia.Prop {
	filters := r.URL.Query()
	first := filters.Get("cursor") == ""
	filters.Del("cursor")
	return inertia.Defer(count).As(name + ".total?" + filters.Encode()).Fresh(first)
}
