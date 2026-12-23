// Package usersessions lets an administrator sign one of a user's browsers out.
package usersessions

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/softdelete"
	"app/models"
	"app/seclog"
)

func Destroy(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Scope(authz.Visible[models.User](r, "id")).With("roles.permissions").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanManage(&user) {
		return web.Fail(auth.Deny("You can't manage a user who holds permissions you don't."))
	}
	id, err := r.PathInt("session")
	if err != nil {
		return web.Fail(auth.Deny("Session not found."))
	}
	row, err := actions.EndDevice(r, user.ID, id)
	if err != nil {
		return web.Fail(err)
	}
	meta := map[string]any{"by": authz.User(r).ID, "session": row.ID}
	if row.IPAddress != nil {
		meta["ip"] = *row.IPAddress
	}
	seclog.FromRequest(r, models.SecSessionRevoked, &user.ID, user.Email, meta)
	i18n.Flash(r, "status", "That browser will be signed out.")
	return web.Back()
}
