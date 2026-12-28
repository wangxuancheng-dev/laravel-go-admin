package actions

import (
	"context"
	"errors"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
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
	items := make([]NotificationItem, len(rows))
	for i, n := range rows {
		items[i] = NotificationItem{
			ID: n.ID, Type: n.Type, Title: n.Title.In(ctx), Body: n.Body.In(ctx),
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

type withoutQueue struct{}

// WithoutQueue makes the notices sent from ctx go out at once, so they arrive
// even when no worker is running. The caller waits for the mail server and
// chat services, and nothing retries a notice they refuse.
func WithoutQueue(ctx context.Context) context.Context {
	return context.WithValue(ctx, withoutQueue{}, true)
}

// noticeConnection is the queue connection for ctx's notices; empty is the default.
func noticeConnection(ctx context.Context) string {
	if ctx.Value(withoutQueue{}) != nil {
		return "sync"
	}
	return ""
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
		// The mailer writes in the user's saved language, or else in ctx's:
		// the workspace's, not that of whoever caused the notice.
		inWorkspace := i18n.WithLocale(ctx, settings.DefaultLocale(ctx))
		sender := mails.SenderFor(ctx)
		sender.Connection = noticeConnection(ctx)
		errs = append(errs, sender.Queue(inWorkspace, &user, noticeMail(ctx, n)))
	}
	if inApp {
		errs = append(errs, notification.Send(ctx, n, &user))
	}
	return errors.Join(errs...)
}

// noticeMail is n as an email, linking to n.Href in the console when it has
// one.
func noticeMail(ctx context.Context, n notifications.Notice) mails.Letter {
	letter := mails.Letter{Subject: n.Title, Lines: []i18n.Text{n.Body}, Preferences: true}
	if n.Href != "" {
		letter.Action = i18n.Key("View details")
		letter.URL = tenancy.ConsoleURL(ctx, n.Href)
	}
	return letter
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
	in := i18n.WithLocale(ctx, settings.DefaultLocale(ctx))
	for _, channel := range channels {
		if channel.Workspace == nil {
			continue
		}
		routes, err := channel.Workspace(ctx)
		if err != nil {
			laravel.Report(ctx, err)
			continue
		}
		notifyGroup(ctx, channel, routes.For(alert), title.In(in), body.In(in))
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
	in := i18n.WithLocale(ctx, settings.DefaultLocale(platform))
	for _, channel := range channels {
		if channel.Operators == nil {
			continue
		}
		routes, err := channel.Operators(platform)
		if err != nil {
			laravel.Report(ctx, err)
			continue
		}
		notifyGroup(ctx, channel, routes.For(alert), title.In(in), body.In(in))
	}
}

func notifyGroup(ctx context.Context, channel module.GroupChannel, route any, title, body string) {
	if route == nil {
		return
	}
	notice := notifications.GroupNotice{Message: channel.Message(title, body)}
	if err := notification.OnConnection(noticeConnection(ctx)).Queue(ctx, notice, notification.Routes{channel.Channel: route}); err != nil {
		laravel.Report(ctx, err)
	}
}
