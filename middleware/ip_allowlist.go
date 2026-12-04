package middleware

import (
	"go.laravel.com/web"

	"app/internal/loginsec"
)

// IPAllowlist blocks requests when the tenant/platform DB has entries and the
// client IP is not among them. An empty list leaves the console and API open.
type IPAllowlist struct{}

func (IPAllowlist) Handle(r *web.Request, next web.Next) *web.Response {
	// Stripe calls from its own addresses; its webhook is authenticated by signature.
	if r.Is("stripe/webhook") {
		return next(r)
	}
	ok, err := loginsec.Allowed(r, r.IP())
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return web.Abortf(403, "Your IP address is not allowed to access this application.")
	}
	return next(r)
}
