package features

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

// Built-in plan → feature flags. Extend as product needs grow.
var plans = map[string][]string{
	"free":       {"articles", "api"},
	"pro":        {"articles", "api", "backups", "impersonation"},
	"enterprise": {"articles", "api", "backups", "impersonation", "metering"},
}

// Enabled reports whether the current tenant (or single-DB install) has flag.
// Platform console always allows every flag for its own tools; check a tenant's
// plan with TenantHas when gating actions against that tenant.
func Enabled(ctx context.Context, flag string) bool {
	if !tenancy.Enabled(ctx) || tenancy.ScopeOf(ctx) == module.Platform {
		return true
	}
	tenant := tenancy.From(ctx).Tenant
	if tenant == nil {
		return false
	}
	return TenantHas(tenant, flag, date.Now(ctx))
}

// TenantHas reports whether tenant currently has flag (honours plan expiry / trial).
func TenantHas(tenant *models.Tenant, flag string, now time.Time) bool {
	if tenant == nil {
		return false
	}
	return PlanHas(tenant.EffectivePlan(now), flag)
}

// PlanHas reports whether plan includes flag.
func PlanHas(plan, flag string) bool {
	if plan == "" {
		plan = "free"
	}
	return slices.Contains(plans[plan], flag)
}

// SetPlan updates a tenant's plan and optional lifecycle dates on the platform database.
func SetPlan(ctx context.Context, tenant *models.Tenant, plan string, trialEnds, expires *time.Time) error {
	if _, ok := plans[plan]; !ok {
		plan = "free"
	}
	return model.Update(tenancy.Platform(ctx), tenant, db.Values{
		"plan":            plan,
		"trial_ends_at":   trialEnds,
		"plan_expires_at": expires,
	})
}

// Plans lists known plan names.
func Plans() []string {
	return []string{"free", "pro", "enterprise"}
}
