package userrestores

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// Store restores a soft-deleted user.
func Store(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.OnlyTrashed[models.User]).With("roles.permissions").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("You can't manage a user who holds permissions you don't."))
	}
	if err := auth.Authorize(r, models.RestoreUser(&user)); err != nil {
		return web.Fail(err)
	}
	if err := actions.CheckUserLimit(r); err != nil {
		if errors.Is(err, actions.ErrUserLimit) {
			inertia.Flash(r, "error", "Your plan's user limit is reached. Upgrade or remove a user first.")
			return web.Redirect(tenancy.Path(r, "/users?trash=1"))
		}
		return web.Fail(err)
	}
	if err := softdelete.Restore(r, &user); err != nil {
		if db.IsUniqueViolation(err) {
			inertia.Flash(r, "error", "Can't restore: that email is already in use.")
			return web.Redirect(tenancy.Path(r, "/users?trash=1"))
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "User restored.")
	return web.Redirect(tenancy.Path(r, "/users?trash=1"))
}
