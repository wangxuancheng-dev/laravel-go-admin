package middleware

import (
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/internal/captcha"
	"app/services"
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
			res.Header.Set("Content-Security-Policy", contentSecurityPolicy(services.From(r).Captcha()))
		}
	}
	return res
}

// contentSecurityPolicy allows what the pages actually load: the Bunny Fonts
// stylesheet in app.html, the configured captcha widget (script, iframe and
// API calls), and avatars or media from a public disk on another host.
func contentSecurityPolicy(cfg captcha.Config) string {
	script := []string{"'self'"}
	style := []string{"'self'", "'unsafe-inline'", "https://fonts.bunny.net"}
	connect := []string{"'self'"}
	frame := []string{"'self'"}
	if cfg.Enabled() && cfg.Driver != captcha.DriverALTCHA {
		hosts := []string{"https://challenges.cloudflare.com"}
		if cfg.Driver == captcha.DriverHCaptcha {
			hosts = []string{"https://hcaptcha.com", "https://*.hcaptcha.com"}
			style = append(style, hosts...)
		}
		script = append(script, hosts...)
		connect = append(connect, hosts...)
		frame = append(frame, hosts...)
	}
	return strings.Join([]string{
		"default-src 'self'",
		"img-src 'self' data: blob: https:",
		"font-src 'self' https://fonts.bunny.net",
		"style-src " + strings.Join(style, " "),
		"script-src " + strings.Join(script, " "),
		"connect-src " + strings.Join(connect, " "),
		"frame-src " + strings.Join(frame, " "),
		"frame-ancestors 'self'",
	}, "; ")
}
