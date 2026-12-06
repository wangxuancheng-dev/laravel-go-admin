package actions

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/internal/softdelete"
	"app/models"
	"app/notifications"
)

func NotifyUser(ctx context.Context, userID int64, typ, title, body string) error {
	return notify(ctx, userID, typ, title, body, true, true)
}

func ListNotifications(ctx context.Context, userID int64) ([]models.Notification, error) {
	return model.Query[models.Notification]().
		Where("user_id", "=", userID).
		OrderByDesc("id").
		Limit(50).
		Get(ctx)
}

func UnreadNotificationCount(ctx context.Context, userID int64) (int, error) {
	return model.Query[models.Notification]().
		Where("user_id", "=", userID).
		WhereNull("read_at").
		Count(ctx)
}

func MarkNotificationRead(ctx context.Context, userID, id int64) error {
	n, err := model.Query[models.Notification]().
		Where("user_id", "=", userID).
		Where("id", "=", id).
		First(ctx)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	return model.Update(ctx, &n, db.Values{"read_at": now})
}

func MarkAllNotificationsRead(ctx context.Context, userID int64) error {
	now := date.Now(ctx)
	_, err := db.Table("notifications").
		Where("user_id", "=", userID).
		WhereNull("read_at").
		Update(ctx, db.Values{"read_at": now})
	return err
}

func notify(ctx context.Context, userID int64, typ, title, body string, mailOn, inApp bool) error {
	if !mailOn && !inApp {
		return nil
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, userID)
	if err != nil {
		if !inApp {
			return nil
		}
		// Prefer creating the in-app row even when the account can't receive mail.
		n := models.Notification{UserID: userID, Type: typ, Title: title, Body: body}
		return model.Create(ctx, &n)
	}
	return notification.Send(ctx, notifications.Notice{
		Type:  typ,
		Title: title,
		Body:  body,
		Mail:  mailOn,
		InApp: inApp,
	}, &user)
}
