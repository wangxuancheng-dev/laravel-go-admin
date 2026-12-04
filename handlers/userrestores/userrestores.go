package userrestores

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// Store restores a soft-deleted user.
func Store(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.OnlyTrashed[models.User]).With("roles").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("Only an administrator can manage another administrator."))
	}
	if err := auth.Authorize(r, models.RestoreUser(&user)); err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Restore(r, &user); err != nil {
		if db.IsUniqueViolation(err) {
			r.Session().Flash("status", "Can't restore: that email is already in use.")
			return web.Redirect(tenancy.Path(r, "/users?trash=1"))
		}
		return web.Fail(err)
	}
	r.Session().Flash("status", "User restored.")
	return web.Redirect(tenancy.Path(r, "/users?trash=1"))
}
