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

	"app/models"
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
