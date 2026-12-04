package actions

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/mail"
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
	mailOn, inApp, err := PreferenceFor(ctx, userID, typ)
	if err != nil {
		return err
	}
	if inApp {
		n := models.Notification{UserID: userID, Type: typ, Title: title, Body: body}
		if err := model.Create(ctx, &n); err != nil {
			return err
		}
	}
	if !mailOn {
		return nil
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, userID)
	if err != nil {
		return nil
	}
	_ = mail.To(user).Send(ctx, mail.Message{
		Subject: title,
		Text:    title + "\n\n" + body,
	})
	return nil
}

// NotifyUsersWith notifies, by their preferences, every live user in ctx's
// database who holds permission (admins hold them all). One user's failure
// doesn't stop the rest.
func NotifyUsersWith(ctx context.Context, permission, typ, title, body string) error {
	users, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).With("roles.permissions").Get(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, user := range users {
		if !user.HasPermission(permission) {
			continue
		}
		errs = append(errs, NotifyUserPreferred(ctx, user.ID, typ, title, body))
	}
	return errors.Join(errs...)
}
