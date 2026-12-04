package metering

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
)

// KeepRollupDays is how long the platform keeps daily usage rows.
const KeepRollupDays = 90

// RollUp copies every ready tenant's daily API counters of the last KeepDays
// days into tenant_usage. Counters live in each tenant's scoped cache, so the
// platform can't rank tenants from them directly. Rerunning overwrites a
// day's row with the latest count.
func RollUp(ctx context.Context) error {
	if !tenancy.Enabled(ctx) {
		return nil
	}
	now := date.Now(ctx).UTC()
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		tenant := tenancy.From(ctx).Tenant
		var rows []models.TenantUsage
		for i := range KeepDays {
			day := now.AddDate(0, 0, -i).Format(time.DateOnly)
			if calls := Count(ctx, day, "api"); calls > 0 {
				rows = append(rows, models.TenantUsage{TenantID: tenant.ID, Day: day, APICalls: calls})
			}
		}
		if len(rows) == 0 {
			return nil
		}
		_, err := model.Upsert(tenancy.Platform(ctx), rows, []string{"tenant_id", "day"}, "api_calls")
		return err
	})
	if err != nil {
		return err
	}
	cutoff := now.AddDate(0, 0, -KeepRollupDays).Format(time.DateOnly)
	_, err = model.Query[models.TenantUsage]().Where("day", "<", cutoff).Delete(tenancy.Platform(ctx))
	return err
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
