package metering

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
)

// Hit increments a daily counter for key when the metering feature is on
// for the current tenant console (platform traffic is never metered here).
func Hit(ctx context.Context, key string) {
	if tenancy.ScopeOf(ctx) != module.Tenant || !features.Enabled(ctx, "metering") {
		return
	}
	day := time.Now().UTC().Format("2006-01-02")
	cacheKey := fmt.Sprintf("meter:%s:%s", day, key)
	_, _ = tenancy.Cache(ctx).IncrementOrAdd(ctx, cacheKey, 1, 48*time.Hour)
}

// Middleware records authenticated API hits under meter:api.
type Middleware struct{}

func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	Hit(r, "api")
	return next(r)
}
