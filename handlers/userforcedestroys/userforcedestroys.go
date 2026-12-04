package userforcedestroys

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// Destroy permanently removes a soft-deleted user.
func Destroy(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.OnlyTrashed[models.User]).With("roles").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("Only an administrator can manage another administrator."))
	}
	if err := auth.Authorize(r, models.ForceDeleteUser(&user)); err != nil {
		return web.Fail(err)
	}
	if err := actions.ForceDeleteUser(r, &user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "User permanently deleted.")
	return web.Redirect(tenancy.Path(r, "/users?trash=1"))
}
