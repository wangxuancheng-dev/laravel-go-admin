// Package profilesessions lets a user sign one of their own browsers out.
package profilesessions

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/tenancy"
)

func Destroy(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	id, err := r.PathInt("session")
	if err != nil {
		return web.Fail(auth.Deny("Session not found."))
	}
	if _, err := actions.EndDevice(r, user.ID, id); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "That browser has been signed out.")
	return web.Redirect(tenancy.Path(r, "/profile"))
}
