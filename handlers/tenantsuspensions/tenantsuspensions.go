package tenantsuspensions

import (
	"errors"
	"log/slog"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/jobs"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	return transition(r, models.TenantReady, models.TenantSuspended, "Tenant suspended.")
}

func Destroy(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	if tenant.Status != models.TenantSuspended {
		return web.Abort(http.StatusConflict)
	}
	busy, err := jobs.TenantBusy(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	if busy {
		inertia.Flash(r, "error", "Another operation on this tenant hasn't finished yet.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}

	if _, err := tenants.Probe(r, tenant); errors.Is(err, tenants.ErrUnusableDatabase) {
		slog.WarnContext(r, "Tenant resume refused; database probe failed.", "tenant", tenant.Code, "error", err)
		inertia.Flash(r, "error", "The database can't be reached or holds no tenant schema. Fix it or probe again before resuming.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := tenants.SetStatus(r, &tenant, models.TenantReady); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Tenant resumed.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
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
