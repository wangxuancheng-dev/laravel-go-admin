package rolerestores

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// Store restores a soft-deleted role.
func Store(r *web.Request) *web.Response {
	role, err := model.Query[models.Role]().Scope(softdelete.OnlyTrashed[models.Role]).With("permissions").FromRoute(r, "role")
	if err != nil {
		return web.Fail(err)
	}
	if !authz.User(r).CanGrantRole(role) {
		return web.Fail(auth.Deny("You can only manage roles whose permissions you hold."))
	}
	if err := auth.Authorize(r, models.RestoreRole(&role)); err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Restore(r, &role); err != nil {
		if db.IsUniqueViolation(err) {
			inertia.Flash(r, "error", "Can't restore: that slug is already in use.")
			return web.Redirect(tenancy.Path(r, "/roles?trash=1"))
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Role restored.")
	return web.Redirect(tenancy.Path(r, "/roles?trash=1"))
}
