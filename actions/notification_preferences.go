package actions

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/models"
	"app/notifications"
)

// PreferenceFor returns mail/in_app flags for an event (defaults both true).
func PreferenceFor(ctx context.Context, userID int64, event string) (mailOn, inApp bool, err error) {
	row, err := model.Query[models.NotificationPreference]().
		Where("user_id", "=", userID).
		Where("event", "=", event).
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return true, true, nil
		}
		return true, true, err
	}
	return row.Mail, row.InApp, nil
}

func UpsertPreference(ctx context.Context, userID int64, event string, mailOn, inApp bool) error {
	row, err := model.Query[models.NotificationPreference]().
		Where("user_id", "=", userID).
		Where("event", "=", event).
		First(ctx)
	if err != nil {
		if !db.IsNotFound(err) {
			return err
		}
		return model.Create(ctx, &models.NotificationPreference{
			UserID: userID,
			Event:  event,
			Mail:   mailOn,
			InApp:  inApp,
		})
	}
	return model.Update(ctx, &row, db.Values{"mail": mailOn, "in_app": inApp})
}

func ListPreferences(ctx context.Context, userID int64, events []string) ([]models.NotificationPreference, error) {
	existing, err := model.Query[models.NotificationPreference]().
		Where("user_id", "=", userID).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	byEvent := map[string]models.NotificationPreference{}
	for _, row := range existing {
		byEvent[row.Event] = row
	}
	out := make([]models.NotificationPreference, 0, len(events))
	for _, event := range events {
		if row, ok := byEvent[event]; ok {
			out = append(out, row)
			continue
		}
		out = append(out, models.NotificationPreference{
			UserID: userID,
			Event:  event,
			Mail:   true,
			InApp:  true,
		})
	}
	return out, nil
}

// NotifyUser sends n to the user the way their preferences for n.Type ask:
// by mail, in the app, both or neither (both when they set none).
func NotifyUser(ctx context.Context, userID int64, n notifications.Notice) error {
	mailOn, inApp, err := PreferenceFor(ctx, userID, n.Type)
	if err != nil {
		return err
	}
	return notify(ctx, userID, n, mailOn, inApp)
}

// NotifyUsersWith notifies, by their preferences, every live user in ctx's
// database who holds permission (admins hold them all). One user's failure
// doesn't stop the rest.
func NotifyUsersWith(ctx context.Context, permission string, n notifications.Notice) error {
	return NotifyOthersWith(ctx, 0, permission, n)
}

// NotifyOthersWith is NotifyUsersWith leaving out actorID, the person who did
// what the notice reports.
func NotifyOthersWith(ctx context.Context, actorID int64, permission string, n notifications.Notice) error {
	users, err := UsersWith(ctx, permission)
	if err != nil {
		return err
	}
	var errs []error
	for _, user := range users {
		if user.ID != actorID {
			errs = append(errs, NotifyUser(ctx, user.ID, n))
		}
	}
	return errors.Join(errs...)
}

// UsersWith lists the live users in ctx's database who hold permission
// (admins hold them all), oldest first.
func UsersWith(ctx context.Context, permission string) ([]models.User, error) {
	return model.Query[models.User]().
		Scope(softdelete.Alive[models.User]).
		HasWhere("roles", func(r *model.Builder[models.Role]) *model.Builder[models.Role] {
			return r.Where("slug", "=", models.AdminRole).
				OrWhereRelationEq("permissions", "slug", permission)
		}).
		OrderBy("id").
		Get(ctx)
}
