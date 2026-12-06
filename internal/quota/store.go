package quota

import (
	"context"
	"maps"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

// refreshEvery bounds how long a process serves limits another server has
// since changed.
const refreshEvery = 30 * time.Second

var (
	quotaMu       sync.RWMutex
	quotaCache    map[string]Limits
	quotaLoadedAt time.Time
)

// ForPlan returns a plan's limits: what the platform saved, else what the
// modules declare.
func ForPlan(plan string) Limits {
	plan = features.NormalizePlan(plan)
	quotaMu.RLock()
	defer quotaMu.RUnlock()
	src := quotaCache
	if src == nil {
		src = defaults()
	}
	return maps.Clone(src[plan])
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
	return ForPlan(tenant.EffectivePlan(date.Now(ctx)))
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
	for _, plan := range features.Plans() {
		out[plan] = ForPlan(plan)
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
		for _, plan := range features.Plans() {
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
	Invalidate()
	EnsureLoaded(ctx)
	return nil
}

// Invalidate clears the in-process limits cache.
func Invalidate() {
	quotaMu.Lock()
	quotaCache = nil
	quotaMu.Unlock()
}

// EnsureLoaded hydrates the cache from plan_limits, again once it is older
// than refreshEvery. A failed read keeps the limits it had.
func EnsureLoaded(ctx context.Context) {
	now := date.Now(ctx)
	quotaMu.RLock()
	fresh := quotaCache != nil && now.Sub(quotaLoadedAt) < refreshEvery
	quotaMu.RUnlock()
	if fresh {
		return
	}

	quotaMu.Lock()
	defer quotaMu.Unlock()
	if quotaCache != nil && now.Sub(quotaLoadedAt) < refreshEvery {
		return
	}

	rows, err := model.Query[models.PlanLimit]().Get(tenancy.Platform(ctx))
	quotaLoadedAt = now
	if err != nil && quotaCache != nil {
		return
	}
	out := defaults()
	for _, row := range rows {
		if limits, ok := out[row.Plan]; ok && declared(row.Slug) {
			limits[row.Slug] = row.Value
		}
	}
	quotaCache = out
}

// defaults is what the modules declare for every plan.
func defaults() map[string]Limits {
	out := map[string]Limits{}
	for _, plan := range features.Plans() {
		out[plan] = Limits{}
		for _, limit := range module.Limits() {
			out[plan][limit.Slug] = limit.Plans[plan]
		}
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
