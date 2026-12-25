package welcome

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

// Index is the home page a workspace's visitors see. The platform has none,
// nor has a host set aside for the console: both open it.
func Index(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Tenant && tenancy.Serves(r, models.DomainPublic) {
		settings.VisitorHead(r, "/", head.Head{})
		return inertia.Render("public/Home", nil)
	}
	if !tenancy.Serves(r, models.DomainConsole) {
		return web.Abort(http.StatusNotFound)
	}
	return Show(r)
}

// Show opens a console: its dashboard, or sign-in for guests.
func Show(r *web.Request) *web.Response {
	if auth.Check(r) {
		return web.RedirectRoute(authz.HomeRoute(r))
	}
	return web.RedirectRoute("login")
}
