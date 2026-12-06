package middleware

import (
	"go.laravel.com/auth"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// EndRevokedSessions signs out a session whose user was signed out
// everywhere after it signed in. It works on every session driver, including
// redis, which can't look sessions up by user.
type EndRevokedSessions struct{}

func (EndRevokedSessions) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || user.ID == 0 || !signedInBySession(r) || !actions.SessionRevoked(r, user) {
		return next(r)
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("login")
}

// signedInBySession is false for tests' ActingAs, whose user doesn't come
// from the session (or the database).
func signedInBySession(r *web.Request) bool {
	_, ok := r.Session().Value[string](session.UserIDKey)
	return ok
}
