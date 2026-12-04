package actions

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// RevokeSessions ends every browser session for user except the current
// request's (when that session belongs to user) and clears the remember-me
// token so a stolen remember cookie cannot mint a new session.
func RevokeSessions(r *web.Request, user *models.User) error {
	if err := model.Update(r, user, db.Values{"remember_token": nil}); err != nil {
		return err
	}
	if r.HasSession() {
		r.Session().DestroyOtherSessions(strconv.FormatInt(user.ID, 10))
	}
	return nil
}

// ClearRememberToken drops the remember-me cookie secret for user without
// touching sessions (used when the caller already handles session teardown).
func ClearRememberToken(ctx context.Context, user *models.User) error {
	return model.Update(ctx, user, db.Values{"remember_token": nil})
}
