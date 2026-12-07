package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/loginsec"
)

const (
	// signedInCookie carries the sign-in time past a remember-me restore,
	// which starts a new session. It expires with the sign-in, so a
	// remember-me cookie alone can't bring an aged sign-in back.
	signedInCookie = "signed_in"
	rememberCookie = "remember_web"
)

// EndAgedSessions signs out a session once its sign-in is older than the
// console's maximum session age, however active it has been. It signs out
// this browser only: auth.Logout would also end the user's remember-me
// cookies on their other devices.
type EndAgedSessions struct{}

func (EndAgedSessions) Handle(r *web.Request, next web.Next) *web.Response {
	var maxAge time.Duration
	if userID, ok := r.Session().Value[string](session.UserIDKey); ok {
		maxAge = loginsec.SessionMaxAge(r)
		at, ok := actions.SignedInAt(r)
		if !ok {
			if at, ok = sentSignedInAt(r, userID); ok {
				actions.KeepSignedInAt(r, at)
			}
		}
		if !ok || !date.Now(r).Before(at.Add(maxAge)) {
			r.Session().Invalidate()
			inertia.Flash(r, "status", "Your sign-in has expired. Please sign in again.")
			return web.RedirectRoute("login").WithoutCookie(rememberCookie).WithoutCookie(signedInCookie)
		}
	}

	res := next(r)
	if c := signedInCookieFor(r, maxAge); c != nil {
		res.WithCookie(c)
	}
	return res
}

// sentSignedInAt reads the sign-in time from the browser's cookie, if it
// belongs to userID.
func sentSignedInAt(r *web.Request, userID string) (time.Time, bool) {
	sent, err := r.Cookie(signedInCookie)
	if err != nil {
		return time.Time{}, false
	}
	id, rest, _ := strings.Cut(sent.Value, "|")
	unix, _, _ := strings.Cut(rest, "|")
	at, err := strconv.ParseInt(unix, 10, 64)
	if id != userID || err != nil {
		return time.Time{}, false
	}
	return time.Unix(at, 0), true
}

// signedInCookieFor returns the cookie to send for the session's sign-in, or
// nil when the browser already holds it. The value includes the maximum age,
// so the cookie is reissued with a new expiry when the policy changes. maxAge
// is zero when the request started signed out (a sign-in request).
func signedInCookieFor(r *web.Request, maxAge time.Duration) *http.Cookie {
	userID, ok := r.Session().Value[string](session.UserIDKey)
	if !ok {
		return nil
	}
	at, ok := actions.SignedInAt(r)
	if !ok {
		return nil
	}
	if maxAge == 0 {
		maxAge = loginsec.SessionMaxAge(r)
	}
	value := userID + "|" + strconv.FormatInt(at.Unix(), 10) + "|" + strconv.FormatInt(int64(maxAge/time.Second), 10)
	if sent, err := r.Cookie(signedInCookie); err == nil && sent.Value == value {
		return nil
	}
	remaining := at.Add(maxAge).Sub(date.Now(r))
	if remaining <= 0 {
		return nil
	}
	return cookie.New(signedInCookie, value, remaining)
}
