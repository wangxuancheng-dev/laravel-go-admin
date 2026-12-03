package middleware

import "go.laravel.com/web"

// APIVersionHeaders advertises the current API version and optional deprecation notice.
type APIVersionHeaders struct{}

func (APIVersionHeaders) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res == nil {
		return nil
	}
	if res.Header.Get("X-API-Version") == "" {
		res.Header.Set("X-API-Version", "v1")
	}
	if res.Header.Get("X-API-Changelog") == "" {
		res.Header.Set("X-API-Changelog", "/docs/api-changelog.md")
	}
	return res
}
