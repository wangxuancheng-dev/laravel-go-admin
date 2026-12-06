package quota

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
)

// Limits a plan sets; 0 means unlimited (for PerMinute, no per-minute limit;
// for BackupKeep, every backup is kept). PerMinute applies to each token or
// API client key; PerDay to the tenant as a whole.
type Limits struct {
	PerMinute int `json:"per_minute"`
	PerDay    int `json:"per_day"`
	StorageMB int `json:"storage_mb"`
	// Users counts every account that isn't in the trash, disabled ones too.
	Users      int `json:"users"`
	BackupKeep int `json:"backup_keep"`
	// LogDays caps how long the tenant may keep operation and security logs.
	LogDays int `json:"log_days"`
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

	// Each token or client key has its own per-minute limit, so one runaway
	// integration doesn't stall the rest; the daily quota is the tenant's.
	if limits.PerMinute > 0 {
		key := tenancy.Key(r, "api-quota:min:"+authz.Credential(r))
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
