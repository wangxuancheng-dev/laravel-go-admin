// Package tenantdomains lets platform operators verify a tenant's custom domain
// and choose what it serves.
package tenantdomains

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/handlers/domains"
	"app/internal/i18n"
	"app/models"
	"app/oplog"
)

func Update(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	domain, err := loadDomain(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[domains.PurposeForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !domain.IsVerified() {
		return i18n.Invalid(r, "purpose", "Verify the domain before choosing what it serves.")
	}
	before := domain.Purpose
	if err := tenants.SetDomainPurpose(r, tenant, &domain, form.Purpose); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{"purpose": before}, map[string]any{"purpose": form.Purpose})
	i18n.Flash(r, "status", "Domain updated.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

func loadDomain(r *web.Request, tenantID int64) (models.TenantDomain, error) {
	return model.Query[models.TenantDomain]().
		Where("id", "=", r.PathValue("domain")).
		Where("tenant_id", "=", tenantID).
		First(r)
}

func Verify(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	domain, err := loadDomain(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	ok, err := tenants.VerifyDomain(r, &domain, tenant)
	if err != nil {
		return web.Fail(err)
	}
	if ok {
		i18n.Flash(r, "status", "Domain verified.")
	} else {
		i18n.Flash(r, "error", "DNS verification failed. Check the domain's TXT or CNAME record.")
	}
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
