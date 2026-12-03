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

	perms := user.PermissionSlugs()
	if scopes := authz.Scopes(r); len(scopes) > 0 && !(len(scopes) == 1 && scopes[0] == "*") {
		filtered := make([]string, 0, len(perms))
		allowed := map[string]bool{}
		for _, s := range scopes {
			allowed[s] = true
		}
		for _, p := range perms {
			if allowed[p] {
				filtered = append(filtered, p)
			}
		}
		perms = filtered
	}
	return web.JSON(map[string]any{
		"id":          user.ID,
		"name":        user.Name,
		"email":       user.Email,
		"is_admin":    user.IsAdmin() && len(authz.Scopes(r)) == 0,
		"permissions": perms,
		"scopes":      authz.Scopes(r),
	})
}
