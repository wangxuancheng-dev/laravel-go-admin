// Package seclog records authentication and security events separately from operation logs.
package seclog

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/i18n"
	"app/internal/useragent"
	"app/models"
	"app/notifications"
)

// Record writes a security log row. Failures are logged but never break the request.
func Record(ctx context.Context, event string, userID *int64, email, ip, ua string, meta map[string]any) {
	entry := models.SecurityLog{Event: event}
	if userID != nil {
		entry.UserID = userID
	}
	if email != "" {
		entry.Email = &email
	}
	if ip != "" {
		entry.IP = &ip
	}
	if ua != "" {
		entry.UserAgent = &ua
	}
	if len(meta) > 0 {
		if raw, err := json.Marshal(meta); err == nil {
			s := string(raw)
			entry.Meta = &s
		}
	}
	if err := model.Create(ctx, &entry); err != nil {
		slog.ErrorContext(ctx, "Security log couldn't be written.", "error", err, "event", event)
	}
	if alert, ok := ownerAlerts[event]; ok && userID != nil {
		err := actions.NotifyUser(ctx, *userID, notifications.Notice{
			Type: models.NotifySecurity, Title: i18n.Key("Account security"), Body: alert.body(ip, ua), Href: alert.href,
		})
		if err != nil {
			slog.ErrorContext(ctx, "Security notice couldn't be sent.", "error", err, "event", event)
		}
	}
}

// ownerAlerts are the changes to an account its owner is told about, so a
// change they didn't make doesn't go unnoticed.
var ownerAlerts = map[string]struct {
	body func(ip, ua string) i18n.Text
	href string
}{
	models.SecNewDevice:        {newDevice, "/profile"},
	models.SecPasskeyRegister:  {fixed("A passkey was added to your account. If it wasn't you, remove it and change your password."), "/profile"},
	models.SecTwoFactorCleared: {fixed("An administrator turned off two-factor authentication on your account. Set it up again from your profile."), "/profile"},
	models.SecSessionsRevoked:  {fixed("An administrator signed your account out of every device."), ""},
	models.SecSessionRevoked:   {fixed("An administrator signed your account out of one browser."), "/profile"},
	models.SecUserDisabled:     {fixed("An administrator disabled your account."), ""},
	models.SecUserEnabled:      {fixed("An administrator enabled your account again."), ""},
}

func fixed(key string) func(ip, ua string) i18n.Text {
	return func(string, string) i18n.Text { return i18n.Key(key) }
}

// newDevice names the browser and address of a sign-in the owner should
// recognise, or else sign out.
func newDevice(ip, ua string) i18n.Text {
	d := useragent.Parse(ua)
	device := i18n.Key("an unknown browser")
	switch {
	case d.Browser != "" && d.OS != "":
		device = i18n.Key(":browser on :os", "browser", d.Browser, "os", d.OS)
	case d.Browser != "" || d.OS != "":
		device = i18n.Literal(d.Browser + d.OS)
	}
	return i18n.Key("Your account was signed in on a browser it hasn't used before: :device, from :ip. If this wasn't you, change your password and sign that browser out on your profile.", "ip", ip).With("device", device)
}

// FromRequest records using common request fields.
func FromRequest(r *web.Request, event string, userID *int64, email string, meta map[string]any) {
	Record(r, event, userID, email, r.IP(), r.Header.Get("User-Agent"), meta)
}

// Prune deletes security logs older than keep.
func Prune(ctx context.Context, keep time.Duration) (int64, error) {
	return model.Query[models.SecurityLog]().
		Where("created_at", "<", date.Now(ctx).Add(-keep)).
		Delete(ctx)
}
