package authz

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"
)

// RedirectIfAuthenticated sends signed-in users to their console's home page.
type RedirectIfAuthenticated struct{}

func (RedirectIfAuthenticated) Handle(r *web.Request, next web.Next) *web.Response {
	if auth.Check(r) {
		return web.RedirectRoute(HomeRoute(r))
	}
	return next(r)
}
