package entitlements

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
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
		"plans":    features.Catalog(r),
		"features": features.KnownFeatures(r),
		"limits":   limitColumns(),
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
	i18n.Flash(r, "status", "Plan entitlements saved.")
	return web.RedirectRoute("platform.entitlements.edit")
}

func ShowMine(r *web.Request) *web.Response {
	plan := models.FreePlan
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
	limits, err := planLimits(r, quota.ForPlan(r, plan), ownStorage)
	if err != nil {
		return web.Fail(err)
	}
	current, _ := features.Find(r, plan)
	return inertia.Render("admin/billing/Plan", inertia.Props{
		"plan":            current.Name,
		"features":        features.FeaturesFor(r, plan),
		"all_features":    offered(r),
		"limits":          limits,
		"trial_ends_at":   trial,
		"plan_expires_at": expires,
	})
}

type limitColumn struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Unit string `json:"unit"`
	Min  int    `json:"min"`
}

func limitColumns() []limitColumn {
	var out []limitColumn
	for _, l := range module.Limits() {
		out = append(out, limitColumn{Slug: l.Slug, Name: l.Name, Unit: l.Unit, Min: l.Min})
	}
	return out
}

type planLimit struct {
	limitColumn
	Value int    `json:"value"`
	Used  *int64 `json:"used"`
	// Note replaces the value, as for a tenant whose files live in its own bucket.
	Note string `json:"note,omitempty"`
}

func planLimits(r *web.Request, values quota.Limits, ownStorage bool) ([]planLimit, error) {
	var out []planLimit
	for _, l := range module.Limits() {
		row := planLimit{limitColumn: limitColumn{Slug: l.Slug, Name: l.Name, Unit: l.Unit, Min: l.Min}, Value: values[l.Slug]}
		if l.Used != nil {
			used, err := l.Used(r)
			if err != nil {
				return nil, err
			}
			row.Used = &used
		}
		if l.Slug == quota.StorageMB && ownStorage {
			row.Note = "Own storage, unlimited"
		}
		out = append(out, row)
	}
	return out, nil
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
