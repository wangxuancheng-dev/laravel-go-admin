package tenancy

import (
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/session"
	"go.laravel.com/web"
)

const sessionKey = "tenancy.console"

// rememberCookie is auth's remember-me cookie; a missing console binding after
// that cookie restores a login is expected (startSession regenerates).
const rememberCookie = "remember_web"

// BindSession records, at login, which console and tenant the session belongs to.
func BindSession(r *web.Request) {
	r.Session().Put(sessionKey, Binding(r))
}

// Binding identifies the current console for session and challenge checks.
func Binding(r *web.Request) string {
	state := From(r)
	if state.Tenant != nil {
		return fmt.Sprintf("tenant:%d", state.Tenant.ID)
	}
	return string(state.Scope)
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
		// ActingAs has no session user id. Remember-me regenerates the session
		// without our binding but still sends remember_web. Any other authenticated
		// session that simply lost its binding (e.g. shared SESSION_DOMAIN) is
		// hostile — log it out instead of claiming this host.
		_, hasSessionUser := r.Session().Value[string](session.UserIDKey)
		if hasSessionUser && !hasRememberCookie(r) {
			if err := auth.Logout(r); err != nil {
				return web.Fail(err)
			}
			return web.RedirectRoute("login")
		}
		BindSession(r)
		return next(r)
	}
	if bound == Binding(r) {
		return next(r)
	}

	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("login")
}

func hasRememberCookie(r *web.Request) bool {
	_, err := r.Cookie(rememberCookie)
	return err == nil
}
