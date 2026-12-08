package usertwofactorclears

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

// Destroy clears another user's TOTP without requiring their code.
func Destroy(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Scope(authz.Visible[models.User](r, "id")).With("roles.permissions").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("You can't manage a user who holds permissions you don't."))
	}
	if user.ID == authz.User(r).ID {
		return web.Invalid("user", "Disable two-factor from your profile instead.")
	}
	if err := actions.ClearTwoFactor(r, &user); err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokeAPIAccess(r, user.ID); err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokeSessions(r, &user); err != nil {
		return web.Fail(err)
	}
	seclog.FromRequest(r, models.SecTwoFactorCleared, &user.ID, user.Email, map[string]any{"by": authz.User(r).ID})
	inertia.Flash(r, "status", "Two-factor authentication cleared.")
	return web.Redirect(tenancy.Path(r, "/users/"+strconv.FormatInt(user.ID, 10)+"/edit"))
}
