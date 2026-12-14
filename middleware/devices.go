package middleware

import (
	"strconv"

	"go.laravel.com/web"

	"app/actions"
	"app/internal/i18n"
	"app/models"
)

// EndSignedOutDevices signs this browser out once its user_sessions row is
// gone: the user or an administrator signed this one browser out. Like
// EndAgedSessions it ends this browser only, never the user's others.
type EndSignedOutDevices struct{}

func (EndSignedOutDevices) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || user.ID == 0 || !signedInBySession(r) || r.Session().Get("impersonating") != nil {
		return next(r)
	}
	userID := strconv.FormatInt(user.ID, 10)
	signedOut, err := actions.KeepDevice(r, user.ID, sentDevice(r, userID))
	if err != nil {
		return web.Fail(err)
	}
	if !signedOut {
		return next(r)
	}
	r.Session().Invalidate()
	i18n.Flash(r, "status", "auth.device_signed_out")
	return web.RedirectRoute("login").WithoutCookie(rememberCookie).WithoutCookie(signedInCookie)
}
