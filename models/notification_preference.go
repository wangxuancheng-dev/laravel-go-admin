package models

import "time"

// Notification event keys of the foundation modules, which declare them in
// Console.Notifications.
const (
	NotifyUserCreated   = "user.created"
	NotifyExportReady   = "export.ready"
	NotifyWebhookFailed = "webhook.failed"
	NotifySecurity      = "security"
	NotifyPlanEnding    = "plan.ending"
	// NotifyAnnouncementPublished is declared by the announcements module.
	NotifyAnnouncementPublished = "announcement.published"
	// NotifyOperationFailed reaches platform operators only.
	NotifyOperationFailed = "tenant_operation.failed"
	// NotifyServerProblem reaches platform operators only.
	NotifyServerProblem = "server.problem"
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
