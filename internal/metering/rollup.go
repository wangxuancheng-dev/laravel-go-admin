package metering

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/daily"
	"app/internal/tenancy"
	"app/models"
)

// KeepRollupDays is how long the platform keeps daily usage rows.
const KeepRollupDays = 90

// RollUp copies every ready tenant's daily API counters of the last KeepDays
// days into tenant_usage. Counters live in each tenant's scoped cache, so the
// platform can't rank tenants from them directly. Rerunning keeps the greater
// of the stored and current count so a cache miss can't lower a day's total.
func RollUp(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		return nil
	}
	now := date.Now(ctx).UTC()
	var errs []error
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		tenant := tenancy.From(ctx).Tenant
		platform := tenancy.Platform(ctx)
		for i := range KeepDays {
			day := now.AddDate(0, 0, -i).Format(time.DateOnly)
			calls := Count(ctx, day, "api")
			if calls <= 0 {
				continue
			}
			existing, err := model.Query[models.TenantUsage]().
				Where("tenant_id", "=", tenant.ID).
				Where("day", "=", day).
				First(platform)
			if err == nil && existing.APICalls >= calls {
				continue
			}
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			_, err = model.Upsert(platform, []models.TenantUsage{{
				TenantID: tenant.ID, Day: day, APICalls: calls,
			}}, []string{"tenant_id", "day"}, "api_calls")
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	cutoff := now.AddDate(0, 0, -KeepRollupDays).Format(time.DateOnly)
	if _, err := model.Query[models.TenantUsage]().Where("day", "<", cutoff).Delete(tenancy.Platform(ctx)); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

type dayTotal struct {
	Day   string
	Calls int64
}

// AllTenantsDaily sums every tenant's API calls on each of the last n UTC
// days, as of the latest rollup.
func AllTenantsDaily(ctx context.Context, n int) ([]daily.Point, error) {
	days := daily.Days(ctx, n)
	totals, err := db.Table("tenant_usage").
		Select("day").
		SelectRaw("sum(api_calls) as calls").
		Where("day", ">=", days[0].Day).
		GroupBy("day").
		Get[dayTotal](ctx)
	if err != nil {
		return nil, err
	}
	byDay := make(map[string]int64, len(totals))
	for _, total := range totals {
		byDay[total.Day] = total.Calls
	}
	return daily.Fill(ctx, n, byDay), nil
}

// TenantCalls is one tenant's API calls over a window.
type TenantCalls struct {
	TenantID int64  `json:"tenant_id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Plan     string `json:"plan"`
	Calls    int64  `json:"calls"`
}

type tenantTotal struct {
	TenantID int64
	Calls    int64
}

// Top ranks tenants by API calls over the last days UTC days, today included,
// as of the latest rollup.
func Top(ctx context.Context, days, limit int) ([]TenantCalls, error) {
	since := date.Now(ctx).UTC().AddDate(0, 0, 1-days).Format(time.DateOnly)
	totals, err := db.Table("tenant_usage").
		Select("tenant_id").
		SelectRaw("sum(api_calls) as calls").
		Where("day", ">=", since).
		GroupBy("tenant_id").
		OrderByRaw("sum(api_calls) desc, tenant_id").
		Limit(limit).
		Get[tenantTotal](ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(totals))
	for i, total := range totals {
		ids[i] = total.TenantID
	}
	tenants, err := model.Query[models.Tenant]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[int64]models.Tenant{}
	for _, tenant := range tenants {
		byID[tenant.ID] = tenant
	}

	out := make([]TenantCalls, 0, len(totals))
	for _, total := range totals {
		tenant := byID[total.TenantID]
		out = append(out, TenantCalls{
			TenantID: total.TenantID, Code: tenant.Code, Name: tenant.Name, Plan: tenant.Plan, Calls: total.Calls,
		})
	}
	return out, nil
}
