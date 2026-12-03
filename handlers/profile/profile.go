package profile

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/authz"
)

func Me(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}

	return web.JSON(map[string]any{
		"id":          user.ID,
		"name":        user.Name,
		"email":       user.Email,
		"is_admin":    user.IsAdmin(),
		"permissions": user.PermissionSlugs(),
	})
}
