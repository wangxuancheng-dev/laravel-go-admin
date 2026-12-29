package middleware

import (
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// CacheControl answers for every response that sets no Cache-Control itself.
// Pages and API answers stay out of shared caches: a CDN in front of a tenant's
// domain might otherwise store one user's page for others. Built assets carry a
// content hash in their name, so they never go stale.
type CacheControl struct{}

func (CacheControl) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res == nil || res.Header.Get("Cache-Control") != "" {
		return res
	}
	value := "private, no-cache"
	// A missing asset must not be remembered as missing.
	if strings.HasPrefix(r.URL.Path, "/build/assets/") && (res.Status == 0 || res.Status == http.StatusOK) {
		value = "public, max-age=31536000, immutable"
	}
	res.Header.Set("Cache-Control", value)
	return res
}
