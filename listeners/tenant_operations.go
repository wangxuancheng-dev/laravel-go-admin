package listeners

import (
	"context"

	laravel "go.laravel.com"

	"app/actions"
	"app/events"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
)

// NotifyOperatorsOfFailedOperation tells every operator who can manage
// tenants, by their notification preferences, so a failed backup or migration
// doesn't wait for someone to open the dashboard.
func NotifyOperatorsOfFailedOperation(ctx context.Context, e events.TenantOperationFailed) error {
	body := i18n.En("ops.tenant_task_failed", "kind", e.Kind, "tenant", e.TenantCode, "detail", e.Message)
	err := actions.NotifyUsersWith(tenancy.Platform(ctx), "platform.tenants.manage", models.NotifyOperationFailed, "Tenant operation failed", body)
	if err != nil {
		laravel.Report(ctx, err)
	}
	actions.NotifyOperatorsGroup(ctx, models.NotifyOperationFailed, "Tenant operation failed", body)
	return nil
}
