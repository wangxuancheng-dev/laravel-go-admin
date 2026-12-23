// Package tenantdomains lets platform operators trigger DNS verification for a
// tenant's custom domain.
package tenantdomains

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/internal/i18n"
	"app/models"
)

func Verify(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	domain, err := model.Query[models.TenantDomain]().
		Where("id", "=", r.PathValue("domain")).
		Where("tenant_id", "=", tenant.ID).
		First(r)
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
