package tenancy

import (
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/internal/module"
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
		return next(r.WithContext(enterPlatform(r.Context())))
	}

	tenant, err := lookupTenant(r, host, cfg.BaseDomain)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !tenant.IsServing() {
		return web.Abort(http.StatusServiceUnavailable)
	}

	ctx, err := Enter(r.Context(), tenant)
	if err != nil {
		return web.Fail(err)
	}
	return next(r.WithContext(ctx))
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
