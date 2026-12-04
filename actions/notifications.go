package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/models"
)

func NotifyUser(ctx context.Context, userID int64, typ, title, body string) error {
	n := models.Notification{
		UserID: userID,
		Type:   typ,
		Title:  title,
		Body:   body,
	}
	if err := model.Create(ctx, &n); err != nil {
		return err
	}

	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, userID)
	if err != nil {
		return nil // in-app row exists; skip mail if user missing
	}
	_ = mail.To(user).Send(ctx, mail.Message{
		Subject: title,
		Text:    fmt.Sprintf("%s\n\n%s", title, body),
	})
	return nil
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
