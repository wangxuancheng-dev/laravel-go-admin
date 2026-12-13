package listeners

import (
	"context"

	laravel "go.laravel.com"

	"app/actions"
	"app/events"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/notifications"
)

// NotifyOperatorsOfFailedOperation tells every operator who can manage
// tenants, by their notification preferences, so a failed backup or migration
// doesn't wait for someone to open the dashboard.
func NotifyOperatorsOfFailedOperation(ctx context.Context, e events.TenantOperationFailed) error {
	n := notifications.Notice{
		Type:  models.NotifyOperationFailed,
		Title: i18n.Key("notify.operation_failed_title"),
		Body: i18n.Key("ops.tenant_task_failed", "tenant", e.TenantCode).
			With("kind", i18n.Key("operation."+e.Kind)).
			With("detail", e.Message),
	}
	err := actions.NotifyUsersWith(tenancy.Platform(ctx), "platform.tenants.manage", n)
	if err != nil {
		laravel.Report(ctx, err)
	}
	actions.NotifyOperatorsGroup(ctx, n.Type, n.Title, n.Body)
	return nil
}
