package impersonation

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/features"
	"app/internal/tenancy"
	"app/models"
)

type Form struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

// Store issues a short-lived tenant user token for platform operators.
func Store(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	if !features.PlanHas(tenant.Plan, "impersonation") {
		return web.Fail(auth.Deny("Impersonation is not enabled for this plan."))
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	tenantCtx, err := tenancy.Enter(r, tenant)
	if err != nil {
		return web.Fail(err)
	}
	user, err := model.Query[models.User]().Where("email", "=", form.Email).First(tenantCtx)
	if err != nil {
		return web.Fail(auth.Deny("That user was not found in this tenant."))
	}

	plain, token, err := actions.IssueTokenForUser(tenantCtx, user.ID, "impersonation", 3600)
	if err != nil {
		return web.Fail(err)
	}

	payload := map[string]any{
		"token":      plain,
		"token_type": "Bearer",
		"expires_at": token.ExpiresAt,
		"tenant":     tenant.Code,
		"email":      user.Email,
		"host_hint":  tenant.Code + "." + tenancy.ConfigFrom(r).BaseDomain,
	}
	if r.ExpectsJSON() {
		return web.Created(payload)
	}
	r.Session().Flash("impersonation", payload)
	r.Session().Flash("status", "Impersonation token issued. Copy it now; it is shown once.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
