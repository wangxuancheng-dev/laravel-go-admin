package tenants

import (
	"time"

	"go.laravel.com/model"

	"app/models"
)

type tenantQuery = *model.Builder[models.Tenant]

// withoutStripePaid excludes tenants Stripe still treats as paid, so operator
// trial/expiry dates don't schedule reminders or mark them ended.
func withoutStripePaid(q tenantQuery) tenantQuery {
	return q.WhereGroup(func(q tenantQuery) tenantQuery {
		return q.WhereNull("stripe_status").OrWhereGroup(func(q tenantQuery) tenantQuery {
			return q.WhereNotIn("stripe_status", []string{"active", "trialing", "past_due"})
		})
	})
}

// EndingBetween narrows q to paid tenants whose plan drops to free after from
// and by to, using the same deadline as models.Tenant.Deadline.
func EndingBetween(q tenantQuery, from, to time.Time) tenantQuery {
	return withoutStripePaid(q.Where("plan", "!=", models.FreePlan)).WhereGroup(func(q tenantQuery) tenantQuery {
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
	return withoutStripePaid(q.Where("plan", "!=", models.FreePlan)).WhereGroup(func(q tenantQuery) tenantQuery {
		return q.Where("plan_expires_at", "<=", now).OrWhereGroup(func(q tenantQuery) tenantQuery {
			return q.WhereNull("plan_expires_at").Where("trial_ends_at", "<=", now)
		})
	})
}
