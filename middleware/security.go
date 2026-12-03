package middleware

import (
	"go.laravel.com/config"
	"go.laravel.com/web"
)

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

	cfg := config.From(r)
	if cfg != nil && cfg.App.Env == config.Production {
		if res.Header.Get("Strict-Transport-Security") == "" {
			res.Header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if res.Header.Get("Content-Security-Policy") == "" {
			res.Header.Set("Content-Security-Policy",
				"default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'self'")
		}
	}
	return res
}
