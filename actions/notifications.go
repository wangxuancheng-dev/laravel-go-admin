package actions

import (
	"context"
	"errors"
	"strings"
	"time"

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
	"app/modules/settings"
	"app/notifications"
)

// NotificationItem is a notice as its reader sees it, in their language.
type NotificationItem struct {
	ID        int64      `json:"id"`
	Type      string     `json:"type"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Href      *string    `json:"href"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// ListNotifications returns the user's latest notices in ctx's language.
func ListNotifications(ctx context.Context, userID int64) ([]NotificationItem, error) {
	rows, err := model.Query[models.Notification]().
		Where("user_id", "=", userID).
		OrderByDesc("id").
		Limit(50).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	loc := i18n.LocaleOf(ctx)
	items := make([]NotificationItem, len(rows))
	for i, n := range rows {
		items[i] = NotificationItem{
			ID: n.ID, Type: n.Type, Title: n.Title.In(loc), Body: n.Body.In(loc),
			Href: n.Href, ReadAt: n.ReadAt, CreatedAt: n.CreatedAt,
		}
	}
	return items, nil
}

// Notices are kept this long once read, and keepNotices at most: the list
// shows only the latest, so older ones would only take up space.
const (
	keepReadNotices = 90 * 24 * time.Hour
	keepNotices     = 365 * 24 * time.Hour
)

// PruneNotifications deletes ctx's notices read longer ago than
// keepReadNotices, and any older than keepNotices.
func PruneNotifications(ctx context.Context) (int64, error) {
	now := date.Now(ctx)
	read, err := db.Table("notifications").Where("read_at", "<", now.Add(-keepReadNotices)).Delete(ctx)
	if err != nil {
		return read, err
	}
	old, err := db.Table("notifications").Where("created_at", "<", now.Add(-keepNotices)).Delete(ctx)
	return read + old, err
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

func notify(ctx context.Context, userID int64, n notifications.Notice, mailOn, inApp bool) error {
	if !mailOn && !inApp {
		return nil
	}
	n.Href = consoleHref(n.Href)
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, userID)
	if err != nil {
		if !inApp {
			return nil
		}
		// Prefer creating the in-app row even when the account can't receive mail.
		row := models.Notification{UserID: userID, Type: n.Type, Title: n.Title, Body: n.Body}
		if n.Href != "" {
			row.Href = &n.Href
		}
		return model.Create(ctx, &row)
	}
	var errs []error
	if mailOn {
		loc := userLocale(ctx, user)
		errs = append(errs, mails.SenderFor(ctx).Queue(ctx, &user, noticeMail(ctx, n, loc)))
	}
	if inApp {
		errs = append(errs, notification.Send(ctx, n, &user))
	}
	return errors.Join(errs...)
}

// noticeMail is n as an email in loc, linking to n.Href in the console when
// it has one.
func noticeMail(ctx context.Context, n notifications.Notice, loc i18n.Locale) mail.Message {
	subject := n.Title.In(loc)
	text := subject + "\n\n" + n.Body.In(loc)
	if n.Href != "" {
		text += "\n\n" + i18n.Key("notify.mail_view", "url", tenancy.ConsoleURL(ctx, n.Href)).In(loc)
	}
	return mail.Message{Subject: subject, Text: text}
}

// userLocale is the language mail to user is written in: the one they last
// used the console in, or the workspace's before they have.
func userLocale(ctx context.Context, user models.User) i18n.Locale {
	if user.Locale == nil {
		return settings.DefaultLocale(ctx)
	}
	return i18n.Parse(*user.Locale)
}

// RememberLocale records loc as the language the user reads the console in,
// when it changed.
func RememberLocale(ctx context.Context, user models.User, loc i18n.Locale) error {
	if user.Locale != nil && i18n.Parse(*user.Locale) == loc {
		return nil
	}
	_, err := db.Table("users").WhereEq("id", user.ID).Update(ctx, db.Values{"locale": string(loc)})
	return err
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
func NotifyWorkspaceGroup(ctx context.Context, alert string, title, body i18n.Text) {
	channels := module.GroupChannels()
	if len(channels) == 0 {
		return
	}
	loc := settings.DefaultLocale(ctx)
	for _, channel := range channels {
		if channel.Workspace == nil {
			continue
		}
		routes, err := channel.Workspace(ctx)
		if err != nil {
			laravel.Report(ctx, err)
			continue
		}
		notifyGroup(ctx, channel, routes.For(alert), title.In(loc), body.In(loc))
	}
}

// NotifyOperatorsGroup queues a platform alert for the operators' group
// chats configured in platform Settings for alert.
func NotifyOperatorsGroup(ctx context.Context, alert string, title, body i18n.Text) {
	channels := module.GroupChannels()
	if len(channels) == 0 {
		return
	}
	platform := tenancy.Platform(ctx)
	loc := settings.DefaultLocale(platform)
	for _, channel := range channels {
		if channel.Operators == nil {
			continue
		}
		routes, err := channel.Operators(platform)
		if err != nil {
			laravel.Report(ctx, err)
			continue
		}
		notifyGroup(ctx, channel, routes.For(alert), title.In(loc), body.In(loc))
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
