package features

import (
	"context"
	"slices"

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
// plan with PlanHas when gating actions against that tenant.
func Enabled(ctx context.Context, flag string) bool {
	if !tenancy.Enabled(ctx) || tenancy.ScopeOf(ctx) == module.Platform {
		return true
	}
	tenant := tenancy.From(ctx).Tenant
	if tenant == nil {
		return false
	}
	return PlanHas(tenant.Plan, flag)
}

// PlanHas reports whether plan includes flag.
func PlanHas(plan, flag string) bool {
	if plan == "" {
		plan = "free"
	}
	return slices.Contains(plans[plan], flag)
}

// SetPlan updates a tenant's plan on the platform database.
func SetPlan(ctx context.Context, tenant *models.Tenant, plan string) error {
	if _, ok := plans[plan]; !ok {
		plan = "free"
	}
	return model.Update(tenancy.Platform(ctx), tenant, db.Values{"plan": plan})
}

// Plans lists known plan names.
func Plans() []string {
	return []string{"free", "pro", "enterprise"}
}
