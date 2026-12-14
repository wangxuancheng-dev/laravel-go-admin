package quota

import (
	"context"
	"maps"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

// refreshEvery bounds how long SharedCache serves limits another server has
// since changed.
const refreshEvery = 30 * time.Second

// Cache is one application's plan limits as last read, kept on its services
// like features.Cache.
type Cache struct {
	mu     sync.RWMutex
	limits map[string]Limits
}

// Runtime is what quota needs from the application's services.
type Runtime interface {
	LimitCache() *Cache
}

func cacheOf(ctx context.Context) *Cache {
	return laravel.ServicesOf[Runtime](ctx).LimitCache()
}

// ForPlan returns a plan's limits: what the platform saved, else what the
// modules declare.
func ForPlan(ctx context.Context, plan string) Limits {
	plan = features.NormalizePlan(ctx, plan)
	c := cacheOf(ctx)
	c.mu.RLock()
	limits, ok := c.limits[plan]
	c.mu.RUnlock()
	if !ok {
		// A plan made since the cache was read has saved nothing yet but what
		// it copied; its tier's defaults are the closest stand-in.
		return tierDefaults(features.TierOf(ctx, plan))
	}
	return maps.Clone(limits)
}

// Current returns the current tenant's limits, and none outside a tenant.
func Current(ctx context.Context) Limits {
	if !tenancy.Enabled(ctx) {
		return Limits{}
	}
	return ForTenant(ctx, tenancy.From(ctx).Tenant)
}

// ForTenant returns the limits of tenant's effective plan.
func ForTenant(ctx context.Context, tenant *models.Tenant) Limits {
	if tenant == nil {
		return Limits{}
	}
	EnsureLoaded(ctx)
	return ForPlan(ctx, tenant.EffectivePlan(date.Now(ctx)))
}

// Reached reports whether the current tenant, using used of limit slug, has
// no room for one more.
func Reached(ctx context.Context, slug string, used int64) bool {
	limit := Current(ctx)[slug]
	return limit > 0 && used >= int64(limit)
}

// StorageLimit is how many bytes of media the current tenant's plan allows;
// 0 means unlimited, as it always is with tenancy off and for a tenant that
// stores files in its own bucket: the limit guards the platform's storage.
func StorageLimit(ctx context.Context) int64 {
	if !tenancy.Enabled(ctx) {
		return 0
	}
	tenant := tenancy.From(ctx).Tenant
	if tenant == nil || tenancy.StorageConfigured(*tenant) {
		return 0
	}
	return int64(ForTenant(ctx, tenant)[StorageMB]) << 20
}

// Matrix returns plan → limits for the entitlements editor.
func Matrix(ctx context.Context) map[string]Limits {
	EnsureLoaded(ctx)
	out := map[string]Limits{}
	for _, plan := range features.Plans(ctx) {
		out[plan] = ForPlan(ctx, plan)
	}
	return out
}

// SaveMatrix stores every plan's value of every declared limit on the
// platform database. A value the matrix leaves out is saved as no limit; a
// value below a limit's Min is raised to it.
func SaveMatrix(ctx context.Context, matrix map[string]Limits) error {
	err := db.Transaction(tenancy.Platform(ctx), func(tx context.Context) error {
		if _, err := model.Query[models.PlanLimit]().Delete(tx); err != nil {
			return err
		}
		for _, plan := range features.Plans(tx) {
			for _, limit := range module.Limits() {
				value := max(matrix[plan][limit.Slug], 0)
				if value > 0 && value < limit.Min {
					value = limit.Min
				}
				if err := model.Create(tx, &models.PlanLimit{Plan: plan, Slug: limit.Slug, Value: value}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	Invalidate(ctx)
	EnsureLoaded(ctx)
	return nil
}

// CopyPlan saves plan to's limits as plan from has them in the loaded cache;
// ctx is on the platform database.
func CopyPlan(ctx context.Context, from, to string) error {
	have := ForPlan(ctx, from)
	for _, limit := range module.Limits() {
		if err := model.Create(ctx, &models.PlanLimit{Plan: to, Slug: limit.Slug, Value: have[limit.Slug]}); err != nil {
			return err
		}
	}
	return nil
}

// Invalidate clears the shared and in-process limits cache.
func Invalidate(ctx context.Context) {
	_ = tenancy.SharedCache(ctx).Forget(ctx, "plan-limits")
	c := cacheOf(ctx)
	c.mu.Lock()
	c.limits = nil
	c.mu.Unlock()
}

// EnsureLoaded hydrates the cache from plan_limits via SharedCache Remember.
// A failed read keeps the limits it had.
func EnsureLoaded(ctx context.Context) {
	limits, err := tenancy.SharedCache(ctx).Remember(ctx, "plan-limits", refreshEvery, loadLimits)
	c := cacheOf(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case err == nil:
		c.limits = limits
	case c.limits == nil:
		c.limits = map[string]Limits{}
		for _, plan := range features.Plans(ctx) {
			c.limits[plan] = tierDefaults(features.TierOf(ctx, plan))
		}
	}
}

func loadLimits(ctx context.Context) (map[string]Limits, error) {
	plans := features.Plans(ctx)
	rows, err := model.Query[models.PlanLimit]().Get(tenancy.Platform(ctx))
	if err != nil {
		return nil, err
	}
	out := map[string]Limits{}
	for _, plan := range plans {
		out[plan] = tierDefaults(features.TierOf(ctx, plan))
	}
	for _, row := range rows {
		if limits, ok := out[row.Plan]; ok && declared(row.Slug) {
			limits[row.Slug] = row.Value
		}
	}
	return out, nil
}

// tierDefaults is what the modules declare for a tier's plans.
func tierDefaults(tier string) Limits {
	out := Limits{}
	for _, limit := range module.Limits() {
		out[limit.Slug] = limit.Tiers[tier]
	}
	return out
}

func declared(slug string) bool {
	for _, limit := range module.Limits() {
		if limit.Slug == slug {
			return true
		}
	}
	return false
}
