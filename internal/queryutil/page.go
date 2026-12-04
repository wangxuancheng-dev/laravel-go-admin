package queryutil

import (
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
