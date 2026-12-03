package tenantplans

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/models"
)

type Form struct {
	Plan string `json:"plan" transform:"lowercase"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Plan, rule.Required, rule.In(features.Plans()...)))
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
	if err := features.SetPlan(r, &tenant, form.Plan); err != nil {
		return web.Fail(err)
	}
	tenant.Plan = form.Plan
	r.Session().Flash("status", "Tenant plan updated.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
