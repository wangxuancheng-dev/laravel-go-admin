package entitlements

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/logretention"
	"app/internal/quota"
	"app/internal/tenancy"
)

type Form struct {
	Matrix map[string][]string     `json:"matrix"`
	Quotas map[string]quota.Limits `json:"quotas"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Matrix, rule.Required),
		rule.Field(&f.Quotas, rule.Required),
	)
}

func Edit(r *web.Request) *web.Response {
	return inertia.Render("platform/Entitlements", inertia.Props{
		"matrix":   features.Matrix(r),
		"quotas":   quota.Matrix(r),
		"plans":    features.Plans(),
		"features": features.KnownFeatures(r),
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
	if err := quota.SaveMatrix(r, form.Quotas); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Plan entitlements saved.")
	return web.RedirectRoute("platform.entitlements.edit")
}

func ShowMine(r *web.Request) *web.Response {
	plan := "free"
	var trial, expires any
	ownStorage := false
	if tenancy.Enabled(r) {
		if t := tenancy.From(r).Tenant; t != nil {
			now := date.Now(r)
			plan = t.EffectivePlan(now)
			trial = t.TrialEndsAt
			expires = t.PlanExpiresAt
			ownStorage = tenancy.StorageConfigured(*t)
		}
	}
	features.EnsureLoaded(r)
	quota.EnsureLoaded(r)
	return inertia.Render("admin/billing/Plan", inertia.Props{
		"plan":            plan,
		"features":        features.FeaturesFor(plan),
		"all_features":    offered(r),
		"quota":           quota.ForPlan(plan),
		"own_storage":     ownStorage,
		"max_log_days":    logretention.MaxDays(r),
		"trial_ends_at":   trial,
		"plan_expires_at": expires,
	})
}

// offered leaves out the features this install can't provide.
func offered(r *web.Request) []features.Offer {
	var out []features.Offer
	for _, f := range features.KnownFeatures(r) {
		if f.Available {
			out = append(out, f)
		}
	}
	return out
}
