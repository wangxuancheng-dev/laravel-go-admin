package models

import "time"

// Known notification preference event keys.
const (
	NotifyUserCreated   = "user.created"
	NotifyExportReady   = "export.ready"
	NotifyWebhookFailed = "webhook.failed"
	NotifySecurity      = "security"
	NotifyPlanEnding    = "plan.ending"
	// NotifyOperationFailed reaches platform operators only.
	NotifyOperationFailed = "tenant_operation.failed"
)

type NotificationPreference struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Event     string    `json:"event"`
	Mail      bool      `json:"mail"`
	InApp     bool      `json:"in_app"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func NotificationEvents() []string {
	return []string{NotifyUserCreated, NotifyExportReady, NotifyWebhookFailed, NotifySecurity, NotifyPlanEnding}
}

// PlatformNotificationEvents adds the events only platform operators receive.
func PlatformNotificationEvents() []string {
	return append(NotificationEvents(), NotifyOperationFailed)
}
