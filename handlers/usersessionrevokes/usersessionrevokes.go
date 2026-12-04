package usersessionrevokes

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

// Store signs the user out of every browser/session (including current ones on other devices).
func Store(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).With("roles.permissions").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("You can't manage a user who holds permissions you don't."))
	}
	if err := actions.RevokeSessions(r, &user); err != nil {
		return web.Fail(err)
	}
	seclog.FromRequest(r, models.SecSessionsRevoked, &user.ID, user.Email, map[string]any{"by": authz.User(r).ID})
	inertia.Flash(r, "status", "All sessions for this user will be signed out.")
	return web.Redirect(tenancy.Path(r, "/users/"+strconv.FormatInt(user.ID, 10)+"/edit"))
}
