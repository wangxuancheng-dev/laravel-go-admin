package userpasswordresets

import (
	"strconv"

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

// Store emails a password-reset link for the route user.
func Store(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Scope(authz.Visible[models.User](r, "id")).With("roles.permissions").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("You can't manage a user who holds permissions you don't."))
	}
	if err := actions.SendPasswordResetLink(r, user.Email); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Password reset link sent.")
	return web.Redirect(tenancy.Path(r, "/users/"+strconv.FormatInt(user.ID, 10)+"/edit"))
}
