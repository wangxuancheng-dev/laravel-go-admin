package tenancy

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"app/models"
)

// stampPlatform marks the active span as the platform console. No-op when
// tracing is off or the context has no recording span.
func stampPlatform(ctx context.Context) {
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.String("console", "platform"),
	)
}

// stampTenant marks the active span with the workspace id and code so traces
// can be filtered per tenant in Jaeger / Grafana / Sentry.
func stampTenant(ctx context.Context, tenant models.Tenant) {
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.String("console", "tenant"),
		attribute.Int64("tenant.id", tenant.ID),
		attribute.String("tenant.code", tenant.Code),
	)
}
