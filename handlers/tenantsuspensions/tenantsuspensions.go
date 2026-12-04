package tenantsuspensions

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	return transition(r, models.TenantReady, models.TenantSuspended, "Tenant suspended.")
}

func Destroy(r *web.Request) *web.Response {
	return transition(r, models.TenantSuspended, models.TenantReady, "Tenant resumed.")
}

func transition(r *web.Request, from, to, status string) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	if tenant.Status != from {
		return web.Abort(http.StatusConflict)
	}

	if err := tenants.SetStatus(r, &tenant, to); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "status", status)
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
