package features

import (
	"context"
	"slices"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

// Built-in defaults used until (and as fallback when) plan_entitlements is empty.
var defaults = map[string][]string{
	"free":       {"articles", "api"},
	"pro":        {"articles", "api", "backups", "impersonation"},
	"enterprise": {"articles", "api", "backups", "impersonation", "metering"},
}

var knownFeatures = []string{"articles", "api", "backups", "impersonation", "metering"}

var (
	mu    sync.RWMutex
	cache map[string][]string
)

// Enabled reports whether the current tenant (or single-DB install) has flag.
// Platform console always allows every flag for its own tools; check a tenant's
// plan with TenantHas when gating actions against that tenant.
func Enabled(ctx context.Context, flag string) bool {
	EnsureLoaded(ctx)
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
	return slices.Contains(FeaturesFor(plan), flag)
}

// FeaturesFor returns feature flags for a plan (cached DB overrides or defaults).
func FeaturesFor(plan string) []string {
	if plan == "" {
		plan = "free"
	}
	mu.RLock()
	defer mu.RUnlock()
	src := cache
	if src == nil {
		src = defaults
	}
	if feats, ok := src[plan]; ok {
		return append([]string{}, feats...)
	}
	return append([]string{}, defaults["free"]...)
}

// SetPlan updates a tenant's plan and optional lifecycle dates on the platform database.
func SetPlan(ctx context.Context, tenant *models.Tenant, plan string, trialEnds, expires *time.Time) error {
	if !slices.Contains(Plans(), plan) {
		plan = "free"
	}
	if err := model.Update(tenancy.Platform(ctx), tenant, db.Values{
		"plan":            plan,
		"trial_ends_at":   trialEnds,
		"plan_expires_at": expires,
	}); err != nil {
		return err
	}
	return tenancy.Forget(ctx, *tenant)
}

// Plans lists known plan names.
func Plans() []string {
	return []string{"free", "pro", "enterprise"}
}

// KnownFeatures lists editable feature flags.
func KnownFeatures() []string {
	return append([]string{}, knownFeatures...)
}

// Matrix returns plan → features for the entitlements editor.
func Matrix(ctx context.Context) map[string][]string {
	EnsureLoaded(ctx)
	return FeaturesSnapshot()
}

// FeaturesSnapshot returns a copy of the current plan matrix.
func FeaturesSnapshot() map[string][]string {
	mu.RLock()
	defer mu.RUnlock()
	src := cache
	if src == nil {
		src = defaults
	}
	return clone(src)
}

// SaveMatrix replaces plan entitlements on the platform database.
func SaveMatrix(ctx context.Context, matrix map[string][]string) error {
	platform := tenancy.Platform(ctx)
	err := db.Transaction(platform, func(tx context.Context) error {
		if _, err := model.Query[models.PlanEntitlement]().Delete(tx); err != nil {
			return err
		}
		for _, plan := range Plans() {
			seen := map[string]bool{}
			for _, feature := range matrix[plan] {
				if !slices.Contains(knownFeatures, feature) || seen[feature] {
					continue
				}
				seen[feature] = true
				if err := model.Create(tx, &models.PlanEntitlement{Plan: plan, Feature: feature}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	Invalidate()
	EnsureLoaded(ctx)
	return nil
}

// Invalidate clears the in-process entitlements cache.
func Invalidate() {
	mu.Lock()
	cache = nil
	mu.Unlock()
}

// EnsureLoaded hydrates the cache from plan_entitlements when present.
func EnsureLoaded(ctx context.Context) {
	mu.RLock()
	if cache != nil {
		mu.RUnlock()
		return
	}
	mu.RUnlock()

	mu.Lock()
	defer mu.Unlock()
	if cache != nil {
		return
	}

	out := clone(defaults)
	rows, err := model.Query[models.PlanEntitlement]().Get(tenancy.Platform(ctx))
	if err == nil && len(rows) > 0 {
		out = map[string][]string{}
		for _, plan := range Plans() {
			out[plan] = []string{}
		}
		for _, row := range rows {
			out[row.Plan] = append(out[row.Plan], row.Feature)
		}
	}
	cache = out
}

func clone(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = append([]string{}, v...)
	}
	return out
}
