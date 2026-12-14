package queryutil

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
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
// count returns an exact int, or a [Capped] from [CountUpTo] when a rough
// number is enough.
func CursorTotal[T int | Capped](r *web.Request, name string, count func(context.Context) (T, error)) *inertia.Prop {
	filters := r.URL.Query()
	first := filters.Get("cursor") == ""
	filters.Del("cursor")
	return inertia.Defer(count).As(name + ".total?" + filters.Encode()).Fresh(first)
}

// Capped is a match count that stops at a cap: More reports that more rows
// match than Count says.
type Capped struct {
	Count int  `json:"count"`
	More  bool `json:"more"`
}

// CountUpTo counts query's matches, reading at most limit+1 rows, so a large
// table costs no more than a small one.
func CountUpTo[T any](ctx context.Context, query *model.Builder[T], limit int) (Capped, error) {
	n, err := query.Limit(limit + 1).Count(ctx)
	return Capped{Count: min(n, limit), More: n > limit}, err
}
