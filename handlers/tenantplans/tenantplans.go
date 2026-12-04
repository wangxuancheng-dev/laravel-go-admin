package tenantplans

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/clocktz"
	"app/internal/features"
	"app/models"
)

// Form takes each date as a calendar day in tz, which then lasts through that
// whole day, or as an exact RFC 3339 time. An empty date clears it.
type Form struct {
	Plan          string `json:"plan" transform:"lowercase"`
	TrialEndsAt   string `json:"trial_ends_at"`
	PlanExpiresAt string `json:"plan_expires_at"`
	Tz            string `json:"tz"`
}

func (f *Form) Rules() validation.Rules {
	zone := clocktz.Parse(f.Tz)
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.In(features.Plans()...)),
		rule.Field(&f.TrialEndsAt, rule.Max(32), validDate(zone)),
		rule.Field(&f.PlanExpiresAt, rule.Max(32), validDate(zone)),
	)
}

func validDate(zone clocktz.Zone) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		if _, err := endOf(zone, field.String()); err != nil {
			return field.Fail("Use a YYYY-MM-DD date.")
		}
		return nil
	})
}

// endOf returns when raw stops being in effect, or nil for an empty date.
func endOf(zone clocktz.Zone, raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if exact, err := time.Parse(time.RFC3339, raw); err == nil {
		return &exact, nil
	}
	_, end, err := clocktz.DayRange(zone, raw)
	if err != nil {
		return nil, err
	}
	if end.IsZero() {
		return nil, nil
	}
	return &end, nil
}

func Update(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	zone := clocktz.Parse(form.Tz)
	trialEnds, err := endOf(zone, form.TrialEndsAt)
	if err != nil {
		return web.Fail(err)
	}
	expires, err := endOf(zone, form.PlanExpiresAt)
	if err != nil {
		return web.Fail(err)
	}
	if err := features.SetPlan(r, &tenant, form.Plan, trialEnds, expires); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Tenant plan updated.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
