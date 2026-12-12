package actions

import (
	"context"
	"errors"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/mails"
	"app/models"
	"app/notifications"
)

func NotifyUser(ctx context.Context, userID int64, typ, title, body string) error {
	return notify(ctx, userID, typ, title, body, "", true, true)
}

func ListNotifications(ctx context.Context, userID int64) ([]models.Notification, error) {
	items, err := model.Query[models.Notification]().
		Where("user_id", "=", userID).
		OrderByDesc("id").
		Limit(50).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	fillMissingAnnouncementHrefs(ctx, items)
	for i := range items {
		items[i].Title = i18n.Localize(ctx, items[i].Title)
		items[i].Body = i18n.Localize(ctx, items[i].Body)
	}
	return items, nil
}

// fillMissingAnnouncementHrefs attaches /announcements/{id} for older
// announcement.published rows that were stored without href.
func fillMissingAnnouncementHrefs(ctx context.Context, items []models.Notification) {
	for i := range items {
		if items[i].Href != nil && strings.TrimSpace(*items[i].Href) != "" {
			continue
		}
		if items[i].Type != models.NotifyAnnouncementPublished {
			continue
		}
		id, err := db.Table("announcements").
			Where("title", "=", items[i].Title).
			WhereNull("deleted_at").
			OrderByDesc("id").
			Value[int64](ctx, "id")
		if err != nil || id == 0 {
			continue
		}
		href := "/announcements/" + fmt.Sprintf("%d", id)
		items[i].Href = &href
	}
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

func notify(ctx context.Context, userID int64, typ, title, body, href string, mailOn, inApp bool) error {
	if !mailOn && !inApp {
		return nil
	}
	href = consoleHref(href)
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, userID)
	if err != nil {
		if !inApp {
			return nil
		}
		// Prefer creating the in-app row even when the account can't receive mail.
		n := models.Notification{UserID: userID, Type: typ, Title: title, Body: body}
		if href != "" {
			n.Href = &href
		}
		return model.Create(ctx, &n)
	}
	var errs []error
	if mailOn {
		message := mail.Message{Subject: title, Text: fmt.Sprintf("%s\n\n%s", title, body)}
		errs = append(errs, mails.SenderFor(ctx).Send(ctx, &user, message))
	}
	if inApp {
		errs = append(errs, notification.Send(ctx, notifications.Notice{Type: typ, Title: title, Body: body, Href: href}, &user))
	}
	return errors.Join(errs...)
}

// consoleHref keeps only a same-console path so notices can't point off-site.
func consoleHref(href string) string {
	href = strings.TrimSpace(href)
	if href == "" || !strings.HasPrefix(href, "/") || strings.HasPrefix(href, "//") {
		return ""
	}
	if strings.ContainsAny(href, " \n\r\t") {
		return ""
	}
	return href
}

// NotifyWorkspaceGroup queues a team alert for the group chats the workspace
// set up for alert, an alert type its module declares in
// Console.GroupAlerts. The queue posts it, retrying when the chat service
// fails, so a slow one never holds up the caller. A failure to queue is
// reported, not returned: the people were already notified, and a retry
// would notify them twice.
func NotifyWorkspaceGroup(ctx context.Context, alert, title, body string) {
	for _, channel := range module.GroupChannels() {
		if channel.Workspace == nil {
			continue
		}
		routes, err := channel.Workspace(ctx)
		if err != nil {
			laravel.Report(ctx, err)
			continue
		}
		notifyGroup(ctx, channel, routes.For(alert), title, body)
	}
}

// NotifyOperatorsGroup queues a platform alert for the operators' group
// chats configured in platform Settings for alert.
func NotifyOperatorsGroup(ctx context.Context, alert, title, body string) {
	platform := tenancy.Platform(ctx)
	for _, channel := range module.GroupChannels() {
		if channel.Operators == nil {
			continue
		}
		routes, err := channel.Operators(platform)
		if err != nil {
			laravel.Report(ctx, err)
			continue
		}
		notifyGroup(ctx, channel, routes.For(alert), title, body)
	}
}

func notifyGroup(ctx context.Context, channel module.GroupChannel, route any, title, body string) {
	if route == nil {
		return
	}
	notice := notifications.GroupNotice{Message: channel.Message(title, body)}
	if err := notification.Queue(ctx, notice, notification.Routes{channel.Channel: route}); err != nil {
		laravel.Report(ctx, err)
	}
}
