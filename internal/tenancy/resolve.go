package tenancy

import (
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/internal/module"
	"app/models"
)

// Resolve binds the console scope, and for tenant hosts the tenant's database,
// from the Host header. Unknown hosts get a 404.
type Resolve struct{}

func (Resolve) Handle(r *web.Request, next web.Next) *web.Response {
	cfg := ConfigFrom(r)
	if !cfg.Enabled {
		return next(r.WithContext(withState(r.Context(), State{Scope: module.Tenant})))
	}

	host := strings.ToLower(r.Hostname())
	if host == cfg.PlatformHost {
		ctx := enterPlatform(r.Context())
		stampConsole(ctx, module.Platform)
		return next(r.WithContext(ctx))
	}

	tenant, err := lookupTenant(r, host, cfg.BaseDomain)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !tenant.IsServing() {
		stampTenantHost(r.Context(), tenant)
		return unavailable(r, tenant)
	}

	ctx, err := Enter(r.Context(), tenant)
	if err != nil {
		return web.Fail(err)
	}
	stampTenantHost(ctx, tenant)
	return next(r.WithContext(ctx))
}

// unavailable answers 503 with a calm status page (or JSON) instead of Abort,
// so APP_DEBUG does not turn a suspended tenant into a stack-trace error page.
func unavailable(r *web.Request, tenant models.Tenant) *web.Response {
	title, message, eyebrow := unavailableCopy(tenant.Status)
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{
			"message": message,
			"reason":  tenant.Status,
			"tenant":  map[string]any{"name": tenant.Name, "code": tenant.Code},
		}).WithStatus(http.StatusServiceUnavailable)
	}
	return web.View("tenant_unavailable", map[string]any{
		"Title":      title,
		"Message":    message,
		"Eyebrow":    eyebrow,
		"TenantName": tenant.Name,
		"TenantCode": tenant.Code,
	}).WithStatus(http.StatusServiceUnavailable)
}

func unavailableCopy(status string) (title, message, eyebrow string) {
	switch status {
	case models.TenantPending:
		return "This workspace is being prepared",
			"Provisioning is still in progress. Please check back in a few minutes.",
			"Not ready yet"
	default:
		return "This workspace is temporarily unavailable",
			"Access is paused right now. If you need it restored, contact the site administrator.",
			"Unavailable"
	}
}

// TrustHosts replaces Laravel's global host check. With tenancy on, tenants
// bring their own domains, so Resolve (on the web and api groups) is the host
// check: it answers 404 to any host that isn't the platform or a tenant.
type TrustHosts struct{}

func (TrustHosts) Handle(r *web.Request, next web.Next) *web.Response {
	if Enabled(r) {
		return next(r)
	}
	return middleware.TrustHosts{}.Handle(r, next)
}

// RequireScope hides routes that belong to the other console.
type RequireScope struct {
	Scope module.Scope
}

func (m RequireScope) Handle(r *web.Request, next web.Next) *web.Response {
	if ScopeOf(r) != m.Scope {
		return web.Abort(http.StatusNotFound)
	}
	return next(r)
}
