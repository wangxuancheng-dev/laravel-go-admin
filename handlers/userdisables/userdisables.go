package userdisables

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
	"app/seclog"
)

// Store disables the user and ends their sessions so they cannot sign back in.
func Store(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Scope(authz.Visible[models.User](r, "id")).With("roles.permissions").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("You can't manage a user who holds permissions you don't."))
	}
	if err := auth.Authorize(r, models.DisableUser(&user)); err != nil {
		return web.Fail(err)
	}
	if user.IsDisabled() {
		inertia.Flash(r, "status", "User is already disabled.")
		return web.Redirect(tenancy.Path(r, "/users/"+strconv.FormatInt(user.ID, 10)+"/edit"))
	}
	if err := actions.SetUserDisabled(r, &user, true); err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokeAPIAccess(r, user.ID); err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokeSessions(r, &user); err != nil {
		return web.Fail(err)
	}
	if err := actions.ForgetActivity(r, user.ID); err != nil {
		return web.Fail(err)
	}
	seclog.FromRequest(r, models.SecUserDisabled, &user.ID, user.Email, map[string]any{"by": authz.User(r).ID})
	inertia.Flash(r, "status", "User disabled. They can no longer sign in.")
	return web.Redirect(tenancy.Path(r, "/users/"+strconv.FormatInt(user.ID, 10)+"/edit"))
}

// Destroy re-enables a disabled user so they can sign in again.
func Destroy(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Scope(authz.Visible[models.User](r, "id")).With("roles.permissions").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("You can't manage a user who holds permissions you don't."))
	}
	if err := auth.Authorize(r, models.EnableUser(&user)); err != nil {
		return web.Fail(err)
	}
	if !user.IsDisabled() {
		inertia.Flash(r, "status", "User is already enabled.")
		return web.Redirect(tenancy.Path(r, "/users/"+strconv.FormatInt(user.ID, 10)+"/edit"))
	}
	if err := actions.SetUserDisabled(r, &user, false); err != nil {
		return web.Fail(err)
	}
	seclog.FromRequest(r, models.SecUserEnabled, &user.ID, user.Email, map[string]any{"by": authz.User(r).ID})
	inertia.Flash(r, "status", "User enabled.")
	return web.Redirect(tenancy.Path(r, "/users/"+strconv.FormatInt(user.ID, 10)+"/edit"))
}
