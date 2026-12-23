package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cookie"
	"go.laravel.com/date"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/i18n"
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
// this browser only, so remember-me cookies on the user's other devices keep
// working.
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
			actions.EndCurrentDevice(r)
			if err := auth.LogoutCurrentDevice(r); err != nil {
				return web.Fail(err)
			}
			i18n.Flash(r, "status", "Your sign-in has expired. Please sign in again.")
			return web.RedirectRoute("login").WithoutCookie(rememberCookie).WithoutCookie(signedInCookie)
		}
	}

	res := next(r)
	if c := signedInCookieFor(r, maxAge); c != nil {
		res.WithCookie(c)
	}
	return res
}

// sentSignedIn reads the browser's signed-in cookie, if it belongs to userID:
// user ID, sign-in time, maximum age and user_sessions row.
func sentSignedIn(r *web.Request, userID string) ([]string, bool) {
	sent, err := r.Cookie(signedInCookie)
	if err != nil {
		return nil, false
	}
	parts := strings.Split(sent.Value, "|")
	return parts, parts[0] == userID
}

// sentSignedInAt reads the sign-in time from the browser's cookie.
func sentSignedInAt(r *web.Request, userID string) (time.Time, bool) {
	parts, ok := sentSignedIn(r, userID)
	if !ok || len(parts) < 2 {
		return time.Time{}, false
	}
	at, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(at, 0), true
}

// sentDevice reads the user_sessions row a remember-me restore carries over,
// or 0 for a cookie from before rows were kept.
func sentDevice(r *web.Request, userID string) int64 {
	parts, ok := sentSignedIn(r, userID)
	if !ok || len(parts) < 4 {
		return 0
	}
	id, _ := strconv.ParseInt(parts[3], 10, 64)
	return id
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
	value := userID + "|" + strconv.FormatInt(at.Unix(), 10) + "|" + strconv.FormatInt(int64(maxAge/time.Second), 10) +
		"|" + strconv.FormatInt(actions.CurrentDevice(r), 10)
	if sent, err := r.Cookie(signedInCookie); err == nil && sent.Value == value {
		return nil
	}
	remaining := at.Add(maxAge).Sub(date.Now(r))
	if remaining <= 0 {
		return nil
	}
	return cookie.New(signedInCookie, value, remaining)
}
