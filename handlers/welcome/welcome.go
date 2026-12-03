package welcome

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/authz"
)

func Show(r *web.Request) *web.Response {
	if auth.Check(r) {
		return web.RedirectRoute(authz.HomeRoute(r))
	}
	return web.RedirectRoute("login")
}
