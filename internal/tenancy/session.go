package tenancy

import (
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/web"
)

const sessionKey = "tenancy.console"

// BindSession records, at login, which console and tenant the session belongs to.
func BindSession(r *web.Request) {
	r.Session().Put(sessionKey, binding(r))
}

// GuardSession logs out a session that signed in on another tenant or console,
// so a cookie shared across hosts (e.g. via SESSION_DOMAIN) never crosses tenants.
type GuardSession struct{}

func (GuardSession) Handle(r *web.Request, next web.Next) *web.Response {
	if !auth.Check(r) {
		return next(r)
	}
	bound, ok := r.Session().Value[string](sessionKey)
	if !ok {
		// Signed in without passing the login form, such as by a remember-me cookie.
		BindSession(r)
		return next(r)
	}
	if bound == binding(r) {
		return next(r)
	}

	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("login")
}

func binding(r *web.Request) string {
	state := From(r)
	if state.Tenant != nil {
		return fmt.Sprintf("tenant:%d", state.Tenant.ID)
	}
	return string(state.Scope)
}
