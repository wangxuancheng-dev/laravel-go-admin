package middleware

import "go.laravel.com/web"

// SecurityHeaders adds conservative defaults for API and admin responses.
type SecurityHeaders struct{}

func (SecurityHeaders) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res == nil {
		return nil
	}
	if res.Header.Get("X-Content-Type-Options") == "" {
		res.Header.Set("X-Content-Type-Options", "nosniff")
	}
	if res.Header.Get("X-Frame-Options") == "" {
		res.Header.Set("X-Frame-Options", "SAMEORIGIN")
	}
	if res.Header.Get("Referrer-Policy") == "" {
		res.Header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	}
	if res.Header.Get("Permissions-Policy") == "" {
		res.Header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	}
	return res
}
