package quota

import (
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
)

// Limits of the foundation modules, which more than one package checks.
// Feature modules declare and check their own.
const (
	// APIPerMinute applies to each token or API client key.
	APIPerMinute = "api_per_minute"
	// APIPerDay applies to the tenant as a whole.
	APIPerDay = "api_per_day"
	StorageMB = "storage_mb"
	// Users counts every account that isn't in the trash, disabled ones too.
	Users       = "users"
	BackupsKept = "backups_kept"
	// LogDays caps how long the tenant may keep operation and security logs.
	LogDays = "log_days"
	// CustomDomains caps how many custom domains a tenant may attach.
	CustomDomains = "custom_domains"
)

// Limits maps limit slugs to a plan's values; a missing or 0 value is no limit.
type Limits map[string]int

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
	limits := ForPlan(r, plan)

	// Each token or client key has its own per-minute limit, so one runaway
	// integration doesn't stall the rest; the daily quota is the tenant's.
	if perMinute := limits[APIPerMinute]; perMinute > 0 {
		key := tenancy.Key(r, "api-quota:min:"+authz.Credential(r))
		if _, err := rate.Attempt(r, key, rate.PerMinute(perMinute)); err != nil {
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
	if perDay := limits[APIPerDay]; perDay > 0 {
		key := tenancy.Key(r, fmt.Sprintf("api-quota:day:%s", date.Now(r).UTC().Format("2006-01-02")))
		if _, err := rate.Attempt(r, key, rate.PerDay(perDay)); err != nil {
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
