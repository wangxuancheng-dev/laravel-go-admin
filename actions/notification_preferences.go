package actions

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/models"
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

// NotifyUserPreferred respects per-event mail / in-app preferences.
func NotifyUserPreferred(ctx context.Context, userID int64, typ, title, body string) error {
	return NotifyUserPreferredHref(ctx, userID, typ, title, body, "")
}

// NotifyUserPreferredHref is NotifyUserPreferred with an optional console path
// to the full record when body is only an excerpt.
func NotifyUserPreferredHref(ctx context.Context, userID int64, typ, title, body, href string) error {
	mailOn, inApp, err := PreferenceFor(ctx, userID, typ)
	if err != nil {
		return err
	}
	return notify(ctx, userID, typ, title, body, href, mailOn, inApp)
}

// NotifyUsersWith notifies, by their preferences, every live user in ctx's
// database who holds permission (admins hold them all). One user's failure
// doesn't stop the rest.
func NotifyUsersWith(ctx context.Context, permission, typ, title, body string) error {
	return NotifyUsersWithHref(ctx, permission, typ, title, body, "")
}

// NotifyUsersWithHref is NotifyUsersWith with an optional console path for the
// full record behind an excerpt body.
func NotifyUsersWithHref(ctx context.Context, permission, typ, title, body, href string) error {
	users, err := model.Query[models.User]().
		Scope(softdelete.Alive[models.User]).
		WhereHas("roles", func(r *model.Builder[models.Role]) *model.Builder[models.Role] {
			return r.Where("slug", "=", models.AdminRole).
				OrWhereRelationEq("permissions", "slug", permission)
		}).
		Get(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, user := range users {
		errs = append(errs, NotifyUserPreferredHref(ctx, user.ID, typ, title, body, href))
	}
	return errors.Join(errs...)
}
