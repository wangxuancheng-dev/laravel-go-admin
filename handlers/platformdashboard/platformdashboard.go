package platformdashboard

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/actions/tenants"
	"app/authz"
	"app/internal/features"
	"app/internal/metering"
	"app/models"
)

// usageDays is the window the API usage ranking sums over.
const usageDays = 7

func Show(r *web.Request) *web.Response {
	total, err := model.Query[models.Tenant]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	ready, err := model.Query[models.Tenant]().Where("status", "=", models.TenantReady).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	pending, err := model.Query[models.Tenant]().Where("status", "=", models.TenantPending).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	suspended, err := model.Query[models.Tenant]().Where("status", "=", models.TenantSuspended).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r)
	ending, err := tenants.EndingBetween(model.Query[models.Tenant](), now, now.AddDate(0, 0, 7)).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	activeOps, err := model.Query[models.TenantOperation]().
		WhereIn("status", []string{models.OperationQueued, models.OperationRunning}).
		OrderByDesc("id").
		Limit(10).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	failedOps, err := model.Query[models.TenantOperation]().
		Where("status", "=", models.OperationFailed).
		OrderByDesc("id").
		Limit(10).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	topUsage, err := metering.Top(r, usageDays, 10)
	if err != nil {
		return web.Fail(err)
	}

	stats := map[string]int{
		"tenants":   total,
		"ready":     ready,
		"pending":   pending,
		"suspended": suspended,
		"ending":    ending,
	}
	if authz.Can(r, "users.view") {
		online, err := actions.CountOnline(r)
		if err != nil {
			return web.Fail(err)
		}
		stats["online"] = online
	}

	return inertia.Render("platform/Dashboard", inertia.Props{
		"stats":      stats,
		"active_ops": activeOps,
		"failed_ops": failedOps,
		"top_usage":  topUsage,
		"plans":      features.Catalog(r),
		"usage_days": usageDays,
	})
}
