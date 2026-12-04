package entitlements

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/tenancy"
)

type Form struct {
	Matrix map[string][]string `json:"matrix"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Matrix, rule.Required))
}

func Edit(r *web.Request) *web.Response {
	return inertia.Render("platform/Entitlements", inertia.Props{
		"matrix":   features.Matrix(r),
		"plans":    features.Plans(),
		"features": features.KnownFeatures(),
	})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := features.SaveMatrix(r, form.Matrix); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("status", "Plan entitlements saved.")
	return web.RedirectRoute("platform.entitlements.edit")
}

func ShowMine(r *web.Request) *web.Response {
	plan := "free"
	var trial, expires any
	if tenancy.Enabled(r) {
		if t := tenancy.From(r).Tenant; t != nil {
			now := date.Now(r)
			plan = t.EffectivePlan(now)
			trial = t.TrialEndsAt
			expires = t.PlanExpiresAt
		}
	}
	return inertia.Render("admin/billing/Plan", inertia.Props{
		"plan":            plan,
		"features":        features.FeaturesFor(plan),
		"all_features":    features.KnownFeatures(),
		"trial_ends_at":   trial,
		"plan_expires_at": expires,
	})
}
