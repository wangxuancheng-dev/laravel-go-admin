package platformdashboard

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/task"
	"go.laravel.com/web"

	"app/actions"
	"app/actions/tenants"
	"app/authz"
	"app/internal/daily"
	"app/internal/features"
	"app/internal/metering"
	"app/models"
)

// usageDays is the window the API usage ranking sums over.
const usageDays = 7

// trendDays is how far back the dashboard charts reach.
const trendDays = 30

type trends struct {
	Tenants []daily.Point `json:"tenants"`
	API     []daily.Point `json:"api"`
}

func Show(r *web.Request) *web.Response {
	var total, ready, pending, suspended, ending, needsMigration, online int
	var activeOps, failedOps []models.TenantOperation
	var topUsage []metering.TenantCalls
	canUsers := authz.Can(r, "users.view")
	now := date.Now(r)
	schemaVersion := tenants.SchemaVersion()

	g := task.NewGroup(r)
	g.Go(func(ctx context.Context) (err error) {
		total, err = model.Query[models.Tenant]().Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		ready, err = model.Query[models.Tenant]().Where("status", "=", models.TenantReady).Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		pending, err = model.Query[models.Tenant]().Where("status", "=", models.TenantPending).Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		suspended, err = model.Query[models.Tenant]().Where("status", "=", models.TenantSuspended).Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		ending, err = tenants.EndingBetween(model.Query[models.Tenant](), now, now.AddDate(0, 0, 7)).Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		needsMigration, err = tenants.FilterMigration(
			model.Query[models.Tenant](), tenants.MigrationPending, schemaVersion,
		).Count(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		activeOps, err = model.Query[models.TenantOperation]().
			WhereIn("status", []string{models.OperationQueued, models.OperationRunning}).
			OrderByDesc("id").
			Limit(10).
			Get(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		failedOps, err = model.Query[models.TenantOperation]().
			Where("status", "=", models.OperationFailed).
			OrderByDesc("id").
			Limit(10).
			Get(ctx)
		return err
	})
	g.Go(func(ctx context.Context) (err error) {
		topUsage, err = metering.Top(ctx, usageDays, 10)
		return err
	})
	if canUsers {
		g.Go(func(ctx context.Context) (err error) {
			online, err = actions.CountOnline(ctx)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return web.Fail(err)
	}

	stats := map[string]int{
		"tenants":         total,
		"ready":           ready,
		"pending":         pending,
		"suspended":       suspended,
		"ending":          ending,
		"needs_migration": needsMigration,
	}
	if canUsers {
		stats["online"] = online
	}

	return inertia.Render("platform/Dashboard", inertia.Props{
		"stats":      stats,
		"active_ops": tenants.ViewOperations(r, activeOps),
		"failed_ops": tenants.ViewOperations(r, failedOps),
		"top_usage":  topUsage,
		"plans":      features.Catalog(r),
		"usage_days": usageDays,
		"trends":     inertia.Defer(loadTrends),
	})
}

func loadTrends(ctx context.Context) (trends, error) {
	created, err := daily.Created(ctx, model.Query[models.Tenant](), trendDays)
	if err != nil {
		return trends{}, err
	}
	api, err := metering.AllTenantsDaily(ctx, trendDays)
	if err != nil {
		return trends{}, err
	}
	return trends{Tenants: created, API: api}, nil
}
