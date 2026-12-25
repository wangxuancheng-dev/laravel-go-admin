package tenancy

import (
	"context"
	"log/slog"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/models"
)

// purposeNone is a host that serves neither the console nor visitors, because
// other domains are set aside for each.
const purposeNone = "none"

// HostPurpose is what host serves for a tenant with these domains: its own
// purpose, or for the tenant's subdomain whatever no domain is set aside for.
func HostPurpose(domains []models.TenantDomain, host string) string {
	var console, public bool
	for _, d := range domains {
		if !d.IsVerified() {
			continue
		}
		if d.Host == host {
			return d.Purpose
		}
		console = console || d.Purpose == models.DomainConsole
		public = public || d.Purpose == models.DomainPublic
	}
	return remaining(console, public)
}

// hostPurpose is HostPurpose for the hosts named in the environment.
func (c Config) hostPurpose(host string) string {
	console, public := slices.Contains(c.ConsoleHosts, host), slices.Contains(c.PublicHosts, host)
	switch {
	case console && public:
		return ""
	case console:
		return models.DomainConsole
	case public:
		return models.DomainPublic
	}
	return remaining(len(c.ConsoleHosts) > 0, len(c.PublicHosts) > 0)
}

// remaining is what a host serves once others are set aside for the console,
// for visitors, or for both.
func remaining(console, public bool) string {
	switch {
	case console && public:
		return purposeNone
	case console:
		return models.DomainPublic
	case public:
		return models.DomainConsole
	}
	return ""
}

// Allows reports whether a host with this purpose serves want.
func Allows(purpose, want string) bool {
	return purpose == "" || purpose == want
}

// Serves reports whether the request's host serves want, models.DomainConsole
// or models.DomainPublic. The platform's hosts, and jobs, serve both.
func Serves(ctx context.Context, want string) bool {
	return Allows(From(ctx).Purpose, want)
}

// RequirePurpose hides routes from hosts set aside for something else.
type RequirePurpose struct {
	Purpose string
}

func (m RequirePurpose) Handle(r *web.Request, next web.Next) *web.Response {
	if !Serves(r, m.Purpose) {
		return web.Abort(http.StatusNotFound)
	}
	return next(r)
}

// setAside is the host ctx's workspace keeps for purpose, or empty: its
// primary domain if that is one of them, else the oldest.
func setAside(ctx context.Context, purpose string) string {
	if !Enabled(ctx) {
		hosts := ConfigFrom(ctx).ConsoleHosts
		if purpose == models.DomainPublic {
			hosts = ConfigFrom(ctx).PublicHosts
		}
		if len(hosts) == 0 {
			return ""
		}
		return hosts[0]
	}
	tenant := From(ctx).Tenant
	if tenant == nil || ScopeOf(ctx) == module.Platform {
		return ""
	}
	return tenantHost(ctx, *tenant, purpose)
}

func tenantHost(ctx context.Context, tenant models.Tenant, purpose string) string {
	domain, err := model.Query[models.TenantDomain]().
		Where("tenant_id", "=", tenant.ID).
		Where("status", "=", models.DomainVerified).
		Where("purpose", "=", purpose).
		OrderByDesc("is_primary").
		OrderBy("id").
		First(Platform(ctx))
	if err != nil && !db.IsNotFound(err) {
		slog.WarnContext(ctx, "Tenant domains couldn't be read.", "tenant", tenant.Code, "error", err)
	}
	return domain.Host
}
