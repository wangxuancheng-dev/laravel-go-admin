package middleware

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
	"app/models"
	"app/services"
)

// RequireTwoFactor holds a signed-in user without two-factor authentication on
// its setup page while AUTH_REQUIRE_TWO_FACTOR is on. An operator
// impersonating them is let through, so support can't enroll someone else's
// authenticator.
type RequireTwoFactor struct{}

func (RequireTwoFactor) Handle(r *web.Request, next web.Next) *web.Response {
	if !services.From(r).RequireTwoFactor() || authz.IsService(r) || r.Session().Get("impersonating") != nil {
		return next(r)
	}
	user := models.CurrentUser(r)
	if user == nil || user.HasTwoFactor() {
		return next(r)
	}
	setup := tenancy.Path(r, "/profile/two-factor")
	if r.URL.Path == setup {
		return next(r)
	}
	// Only page visits are sent to the setup page. A background request (the
	// header's notification stream, a fetch) would follow the redirect and
	// render setup for nobody to see.
	background := r.ExpectsJSON() || strings.Contains(r.Header.Get("Accept"), "text/event-stream")
	if background && r.Header.Get("X-Inertia") == "" {
		return web.JSON(map[string]string{
			"message": "Set up two-factor authentication to continue.",
		}).WithStatus(http.StatusForbidden)
	}
	return web.Redirect(setup)
}
