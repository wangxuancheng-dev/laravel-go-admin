package middleware

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/cookie"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/i18n"
	"app/models"
	"app/seclog"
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
	if err := auth.LogoutCurrentDevice(r); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "This browser was signed out. Please sign in again.")
	return web.RedirectRoute("login").WithoutCookie(rememberCookie).WithoutCookie(signedInCookie)
}

// RememberDevices gives a browser that signs in its known-device cookie, and
// tells the user of a sign-in on a browser their account hasn't used.
type RememberDevices struct{}

func (RememberDevices) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if !r.HasSession() {
		return res
	}
	if token, ok := actions.PullDeviceCookie(r); ok {
		res.WithCookie(cookie.Forever(actions.KnownDeviceCookie, token))
	}
	if actions.PullNewDevice(r) {
		if user := models.CurrentUser(r); user != nil {
			seclog.FromRequest(r, models.SecNewDevice, &user.ID, user.Email, nil)
		}
	}
	return res
}
