package quota

import (
	"context"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/features"
	"app/internal/tenancy"
	"app/models"
)

var defaultQuotas = map[string]Limits{
	"free":       {PerMinute: 60, PerDay: 5000},
	"pro":        {PerMinute: 120, PerDay: 50000},
	"enterprise": {PerMinute: 600, PerDay: 0},
}

// refreshEvery bounds how long a process serves limits another server has
// since changed.
const refreshEvery = 30 * time.Second

var (
	quotaMu       sync.RWMutex
	quotaCache    map[string]Limits
	quotaLoadedAt time.Time
)

// ForPlan returns API limits for a plan (DB overrides or built-in defaults).
func ForPlan(plan string) Limits {
	if plan == "" {
		plan = "free"
	}
	quotaMu.RLock()
	defer quotaMu.RUnlock()
	src := quotaCache
	if src == nil {
		src = defaultQuotas
	}
	if limits, ok := src[plan]; ok {
		return limits
	}
	return defaultQuotas["free"]
}

// Matrix returns plan → limits for the entitlements editor.
func Matrix(ctx context.Context) map[string]Limits {
	EnsureLoaded(ctx)
	quotaMu.RLock()
	defer quotaMu.RUnlock()
	src := quotaCache
	if src == nil {
		src = defaultQuotas
	}
	out := make(map[string]Limits, len(features.Plans()))
	for _, plan := range features.Plans() {
		if limits, ok := src[plan]; ok {
			out[plan] = limits
		} else {
			out[plan] = defaultQuotas["free"]
		}
	}
	return out
}

// SaveMatrix replaces plan quotas on the platform database.
func SaveMatrix(ctx context.Context, matrix map[string]Limits) error {
	platform := tenancy.Platform(ctx)
	err := db.Transaction(platform, func(tx context.Context) error {
		if _, err := model.Query[models.PlanQuota]().Delete(tx); err != nil {
			return err
		}
		for _, plan := range features.Plans() {
			limits, ok := matrix[plan]
			if !ok {
				limits = defaultQuotas[plan]
			}
			if limits.PerMinute < 0 {
				limits.PerMinute = 0
			}
			if limits.PerDay < 0 {
				limits.PerDay = 0
			}
			if err := model.Create(tx, &models.PlanQuota{
				Plan: plan, PerMinute: limits.PerMinute, PerDay: limits.PerDay,
			}); err != nil {
				return err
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

// Invalidate clears the in-process quota cache.
func Invalidate() {
	quotaMu.Lock()
	quotaCache = nil
	quotaMu.Unlock()
}

// EnsureLoaded hydrates the cache from plan_quotas, again once it is older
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

	rows, err := model.Query[models.PlanQuota]().Get(tenancy.Platform(ctx))
	quotaLoadedAt = now
	if err != nil && quotaCache != nil {
		return
	}
	out := cloneLimits(defaultQuotas)
	if err == nil && len(rows) > 0 {
		out = map[string]Limits{}
		for _, plan := range features.Plans() {
			out[plan] = defaultQuotas[plan]
		}
		for _, row := range rows {
			out[row.Plan] = Limits{PerMinute: row.PerMinute, PerDay: row.PerDay}
		}
	}
	quotaCache = out
}

func cloneLimits(in map[string]Limits) map[string]Limits {
	out := make(map[string]Limits, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
