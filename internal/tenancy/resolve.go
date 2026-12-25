package tenancy

import (
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/lang"

	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/models"
)

// Resolve binds the console scope, and for tenant hosts the tenant's database,
// from the Host header. Unknown hosts get a 404.
type Resolve struct{}

func (Resolve) Handle(r *web.Request, next web.Next) *web.Response {
	cfg := ConfigFrom(r)
	host := strings.ToLower(r.Hostname())
	if !cfg.Enabled {
		return next(r.WithContext(withState(r.Context(), State{Scope: module.Tenant, Purpose: cfg.hostPurpose(host)})))
	}

	if cfg.IsPlatformHost(host) {
		ctx := AsPlatform(r.Context())
		stampConsole(ctx, module.Platform)
		return next(r.WithContext(ctx))
	}

	tenant, purpose, err := lookupTenant(r, host, cfg.BaseDomain)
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
	state := From(ctx)
	state.Purpose = purpose
	ctx = withState(ctx, state)
	stampTenantHost(ctx, tenant)
	return next(r.WithContext(ctx))
}

// unavailable answers 503 with a calm status page (or JSON) instead of Abort,
// so APP_DEBUG does not turn a suspended tenant into a stack-trace error page.
func unavailable(r *web.Request, tenant models.Tenant) *web.Response {
	// Resolve runs before the locale middleware, so the page reads it here.
	loc := i18n.Detect(r)
	ctx := i18n.WithLocale(r, loc)
	eyebrow, title, message := "Unavailable", "This workspace is temporarily unavailable",
		"Access is paused right now. If you need it restored, contact the site administrator."
	if tenant.Status == models.TenantPending {
		eyebrow, title, message = "Not ready yet", "This workspace is being prepared",
			"Provisioning is still in progress. Please check back in a few minutes."
	}
	title, message = lang.Get(ctx, title), lang.Get(ctx, message)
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
		"Eyebrow":    lang.Get(ctx, eyebrow),
		"Lang":       string(loc),
		"TenantName": tenant.Name,
		"TenantCode": tenant.Code,
	}).WithStatus(http.StatusServiceUnavailable)
}

// TrustHosts replaces Laravel's global host check. With tenancy on, tenants
// bring their own domains, so Resolve (on the web and api groups) is the host
// check: it answers 404 to any host that isn't the platform or a tenant.
// With tenancy off, CONSOLE_HOSTS and PUBLIC_HOSTS are trusted beside APP_URL.
type TrustHosts struct{}

func (TrustHosts) Handle(r *web.Request, next web.Next) *web.Response {
	cfg, host := ConfigFrom(r), strings.ToLower(r.Hostname())
	if cfg.Enabled || slices.Contains(cfg.ConsoleHosts, host) || slices.Contains(cfg.PublicHosts, host) {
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
