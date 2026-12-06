package quota

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

// Limits for API traffic and media storage by effective plan; 0 means unlimited
// (except PerMinute, where 0 turns the per-minute limit off as well).
type Limits struct {
	PerMinute int `json:"per_minute"`
	PerDay    int `json:"per_day"`
	StorageMB int `json:"storage_mb"`
}

// Middleware enforces per-tenant API quotas on authenticated /api/v1 traffic.
type Middleware struct{}

func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	if !tenancy.Enabled(r) || tenancy.ScopeOf(r) != module.Tenant {
		return next(r)
	}
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return next(r)
	}
	EnsureLoaded(r)
	plan := tenant.EffectivePlan(date.Now(r))
	limits := ForPlan(plan)

	if limits.PerMinute > 0 {
		key := tenancy.Key(r, "api-quota:min")
		if _, err := rate.Attempt(r, key, rate.PerMinute(limits.PerMinute)); err != nil {
			var tooMany *rate.TooManyAttemptsError
			if errors.As(err, &tooMany) {
				return web.JSON(map[string]any{
					"message":     "API rate limit exceeded.",
					"retry_after": tooMany.RetryAfter.Seconds(),
					"limit":       "per_minute",
					"plan":        plan,
				}).WithStatus(http.StatusTooManyRequests)
			}
			return web.Fail(err)
		}
	}
	if limits.PerDay > 0 {
		key := tenancy.Key(r, fmt.Sprintf("api-quota:day:%s", time.Now().UTC().Format("2006-01-02")))
		if _, err := rate.Attempt(r, key, rate.PerDay(limits.PerDay)); err != nil {
			var tooMany *rate.TooManyAttemptsError
			if errors.As(err, &tooMany) {
				return web.JSON(map[string]any{
					"message": "Daily API quota exceeded.",
					"limit":   "per_day",
					"plan":    plan,
				}).WithStatus(http.StatusTooManyRequests)
			}
			return web.Fail(err)
		}
	}
	return next(r)
}
