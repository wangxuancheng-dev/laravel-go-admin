package tenants

import (
	"time"

	"go.laravel.com/model"

	"app/models"
)

type tenantQuery = *model.Builder[models.Tenant]

// EndingBetween narrows q to paid tenants whose plan drops to free after from
// and by to, using the same deadline as models.Tenant.Deadline.
func EndingBetween(q tenantQuery, from, to time.Time) tenantQuery {
	return q.Where("plan", "!=", "free").WhereGroup(func(q tenantQuery) tenantQuery {
		return q.WhereGroup(func(q tenantQuery) tenantQuery {
			return q.Where("plan_expires_at", ">", from).Where("plan_expires_at", "<=", to)
		}).OrWhereGroup(func(q tenantQuery) tenantQuery {
			return q.WhereNull("plan_expires_at").Where("trial_ends_at", ">", from).Where("trial_ends_at", "<=", to)
		})
	})
}

// Ended narrows q to tenants still on a paid plan whose deadline has passed,
// so they already run on free features.
func Ended(q tenantQuery, now time.Time) tenantQuery {
	return q.Where("plan", "!=", "free").WhereGroup(func(q tenantQuery) tenantQuery {
		return q.Where("plan_expires_at", "<=", now).OrWhereGroup(func(q tenantQuery) tenantQuery {
			return q.WhereNull("plan_expires_at").Where("trial_ends_at", "<=", now)
		})
	})
}
