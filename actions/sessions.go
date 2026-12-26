package actions

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/loginsec"
	"app/models"
)

// sessionVersionKey holds the users.session_version a session signed in at.
const sessionVersionKey = "auth.session_version"

// RevokeSessions ends every browser session for user except the current
// request's (when that session belongs to user) and clears the remember-me
// token. API credentials have their own lifecycle via RevokeAPIAccess.
//
// Bumping session_version is what ends the sessions: SessionRevoked turns
// them away on any driver. DestroyOtherSessions only tidies up stores that
// index sessions by user (database); redis has no such index.
func RevokeSessions(r *web.Request, user *models.User) error {
	if err := model.Update(r, user, db.Values{"remember_token": nil}); err != nil {
		return err
	}
	if _, err := db.Table("users").WhereEq("id", user.ID).Increment(r, "session_version", 1); err != nil {
		return err
	}
	user.SessionVersion++
	if err := EndOtherDevices(r, user.ID); err != nil {
		return err
	}
	if !r.HasSession() {
		return nil
	}
	if current := models.CurrentUser(r); current != nil && current.ID == user.ID {
		r.Session().Put(sessionVersionKey, user.SessionVersion)
	}
	r.Session().DestroyOtherSessions(strconv.FormatInt(user.ID, 10))
	return nil
}

// signedInAtKey holds when the session signed in, in Unix seconds.
const signedInAtKey = "auth.signed_in_at"

// StampSession records, at sign-in, the session version the signed-in user is
// on, when they signed in, and the browser they signed in on. An impersonated
// session lists no browser: the user didn't sign in.
func StampSession(r *web.Request) {
	user := models.CurrentUser(r)
	if user == nil {
		return
	}
	r.Session().Put(sessionVersionKey, user.SessionVersion)
	r.Session().Put(signedInAtKey, date.Now(r).Unix())
	if r.Session().Get("impersonating") != nil {
		return
	}
	// KeepDevice starts the row on the next request if this one can't.
	if err := startDevice(r, user.ID, true); err != nil {
		slog.ErrorContext(r, "Signed-in browser couldn't be recorded.", "error", err)
	}
}

// SignedInAt returns when the session signed in.
func SignedInAt(r *web.Request) (time.Time, bool) {
	at, ok := r.Session().Value[int64](signedInAtKey)
	return time.Unix(at, 0), ok
}

// SignInAged reports whether the session is past the console's maximum age,
// in the grace its user has to sign in again.
func SignInAged(r *web.Request) bool {
	at, ok := SignedInAt(r)
	return ok && !date.Now(r).Before(at.Add(loginsec.SessionMaxAge(r)))
}

// KeepSignedInAt carries the original sign-in time into a session that a
// remember-me cookie restored.
func KeepSignedInAt(r *web.Request, at time.Time) {
	r.Session().Put(signedInAtKey, at.Unix())
}

// SessionRevoked reports whether user's sessions were revoked after this one
// signed in. A session with no stamp, from before stamping or restored by a
// remember-me cookie (which revoking clears), takes the current version.
func SessionRevoked(r *web.Request, user *models.User) bool {
	stamped, ok := r.Session().Value[int](sessionVersionKey)
	if !ok {
		r.Session().Put(sessionVersionKey, user.SessionVersion)
		return false
	}
	return stamped != user.SessionVersion
}

// SignOutEverywhere revokes user's API credentials and browser sessions, for
// when their account changes in a way that must end access already handed out.
func SignOutEverywhere(r *web.Request, user *models.User) error {
	if err := RevokeAPIAccess(r, user.ID); err != nil {
		return err
	}
	return RevokeSessions(r, user)
}

// RevokeAPIAccess deletes personal access tokens and user-owned API clients.
// Service-account clients (user_id null) are left alone.
func RevokeAPIAccess(ctx context.Context, userID int64) error {
	if _, err := model.Query[models.PersonalAccessToken]().Where("user_id", "=", userID).Delete(ctx); err != nil {
		return err
	}
	_, err := model.Query[models.APIClient]().Where("user_id", "=", userID).Delete(ctx)
	return err
}

// ClearRememberToken drops the remember-me cookie secret for user without
// touching sessions (used when the caller already handles session teardown).
func ClearRememberToken(ctx context.Context, user *models.User) error {
	return model.Update(ctx, user, db.Values{"remember_token": nil})
}
