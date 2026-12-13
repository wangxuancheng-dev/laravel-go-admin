package metering

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/internal/daily"
	"app/internal/module"
	"app/internal/tenancy"
)

// KeepDays is how many days of counters are kept, matching the usage page.
const KeepDays = 14

// Hit increments a daily counter for key in the tenant console, on every
// plan, so usage history exists before anyone bills or limits by it
// (platform traffic is never metered here).
func Hit(ctx context.Context, key string) {
	if tenancy.ScopeOf(ctx) != module.Tenant {
		return
	}
	day := date.Now(ctx).UTC().Format("2006-01-02")
	cacheKey := fmt.Sprintf("meter:%s:%s", day, key)
	_, _ = tenancy.Cache(ctx).IncrementOrAdd(ctx, cacheKey, 1, (KeepDays+1)*24*time.Hour)
}

// Count returns the stored counter for day (UTC YYYY-MM-DD) and key.
func Count(ctx context.Context, day, key string) int64 {
	val, ok, err := tenancy.Cache(ctx).Get[int64](ctx, fmt.Sprintf("meter:%s:%s", day, key))
	if err != nil || !ok {
		return 0
	}
	return val
}

// LastDays returns api hit counts for the last n UTC days (oldest first).
func LastDays(ctx context.Context, n int) []map[string]any {
	if n < 1 {
		n = 1
	}
	out := make([]map[string]any, 0, n)
	now := date.Now(ctx).UTC()
	for i := n - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		out = append(out, map[string]any{
			"day": day,
			"api": Count(ctx, day, "api"),
		})
	}
	return out
}

// Daily returns this workspace's API requests on each of the last n UTC days.
func Daily(ctx context.Context, n int) []daily.Point {
	out := daily.Days(ctx, n)
	for i := range out {
		out[i].Value = Count(ctx, out[i].Day, "api")
	}
	return out
}

// Middleware records authenticated API hits under meter:api.
type Middleware struct{}

func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	Hit(r, "api")
	return next(r)
}
