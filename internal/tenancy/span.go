package tenancy

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"app/internal/module"
	"app/models"
)

// stampConsole marks which console the active span belongs to. No-op when
// tracing is off or the context has no recording span.
func stampConsole(ctx context.Context, scope module.Scope) {
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.String("console", string(scope)),
	)
}

// stampTenantRef attaches workspace id and code without changing console.
// Platform handlers that Enter a tenant keep console=platform and still filter
// by tenant.id / tenant.code.
func stampTenantRef(ctx context.Context, tenant models.Tenant) {
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.Int64("tenant.id", tenant.ID),
		attribute.String("tenant.code", tenant.Code),
	)
}

// stampTenantHost marks a tenant-host request or a single-tenant job attempt.
func stampTenantHost(ctx context.Context, tenant models.Tenant) {
	stampConsole(ctx, module.Tenant)
	stampTenantRef(ctx, tenant)
}
