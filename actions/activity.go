package actions

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// OnlineWindow is how recently a user must have made a request to count as online.
const OnlineWindow = 5 * time.Minute

// activityInterval caps last_active_at writes to one per user per interval.
const activityInterval = time.Minute

// OnlineSince is the earliest last_active_at that still counts as online.
func OnlineSince(ctx context.Context) time.Time {
	return date.Now(ctx).Add(-OnlineWindow)
}

// CountOnline counts the users that made a request within OnlineWindow.
func CountOnline(ctx context.Context) (int, error) {
	return model.Query[models.User]().Scope(softdelete.Alive[models.User]).
		Where("last_active_at", ">=", OnlineSince(ctx)).
		Count(ctx)
}

// ForgetActivity takes a signed-out user off the online list at once, and
// lets their next sign-in be recorded without waiting out activityInterval.
func ForgetActivity(ctx context.Context, userID int64) error {
	if err := tenancy.Cache(ctx).Forget(ctx, activityKey(userID)); err != nil {
		return err
	}
	_, err := db.Table("users").WhereEq("id", userID).Update(ctx, db.Values{"last_active_at": nil})
	return err
}

// TouchActivity records that the user made a request now, at most once per
// activityInterval. It leaves updated_at alone: activity is not an edit.
func TouchActivity(ctx context.Context, userID int64) error {
	first, err := tenancy.Cache(ctx).Add(ctx, activityKey(userID), true, activityInterval)
	if err != nil || !first {
		return err
	}
	_, err = db.Table("users").WhereEq("id", userID).Update(ctx, db.Values{"last_active_at": date.Now(ctx)})
	return err
}

func activityKey(userID int64) string {
	return "activity:" + strconv.FormatInt(userID, 10)
}
