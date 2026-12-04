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
// request's (when that session belongs to user), clears the remember-me
// token, and deletes personal access tokens plus user-linked API clients so
// a stolen bearer key cannot outlive "sign out everywhere".
func RevokeSessions(r *web.Request, user *models.User) error {
	if err := RevokeAPIAccess(r, user.ID); err != nil {
		return err
	}
	if err := model.Update(r, user, db.Values{"remember_token": nil}); err != nil {
		return err
	}
	if r.HasSession() {
		r.Session().DestroyOtherSessions(strconv.FormatInt(user.ID, 10))
	}
	return nil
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
