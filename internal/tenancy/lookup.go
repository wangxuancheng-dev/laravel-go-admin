package tenancy

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// hostTTL bounds how long a process may serve a stale host lookup
// when the cache store isn't shared between processes (CACHE_STORE=memory).
// With a shared store, Forget makes every change visible on the next request.
const hostTTL = time.Minute

func hostKey(host string) string {
	return "tenancy:host:" + host
}

// hostEntry is what the cache keeps of a host.
type hostEntry struct {
	TenantID int64  `json:"tenant_id"`
	Purpose  string `json:"purpose"`
}

// lookupTenant resolves host, and what it serves, through the cache. The cache
// never holds DatabaseURL, so a shared cache dump cannot yield DSNs.
// Unknown hosts aren't cached, so a tenant answers as soon as it's created.
// Cache failures fall back to the database.
func lookupTenant(ctx context.Context, host, baseDomain string) (models.Tenant, string, error) {
	entry, ok, err := cache.Get[hostEntry](ctx, hostKey(host))
	if err != nil {
		slog.WarnContext(ctx, "Tenant cache read failed.", "host", host, "error", err)
	}
	if ok {
		tenant, err := model.Query[models.Tenant]().Find(ctx, entry.TenantID)
		if err == nil {
			return tenant, entry.Purpose, nil
		}
		if !db.IsNotFound(err) {
			return models.Tenant{}, "", err
		}
		if err := cache.Forget(ctx, hostKey(host)); err != nil {
			slog.WarnContext(ctx, "Tenant cache forget failed.", "host", host, "error", err)
		}
	}

	tenant, err := findTenantByHost(ctx, host, baseDomain)
	if err != nil {
		return tenant, "", err
	}
	domains, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Get(ctx)
	if err != nil {
		return tenant, "", err
	}
	purpose := HostPurpose(domains, host)
	if err := cache.Put(ctx, hostKey(host), hostEntry{TenantID: tenant.ID, Purpose: purpose}, hostTTL); err != nil {
		slog.WarnContext(ctx, "Tenant cache write failed.", "host", host, "error", err)
	}
	return tenant, purpose, nil
}

func findTenantByHost(ctx context.Context, host, baseDomain string) (models.Tenant, error) {
	domain, err := model.Query[models.TenantDomain]().
		Where("host", "=", host).
		Where("status", "=", models.DomainVerified).
		First(ctx)
	if err == nil {
		return model.Query[models.Tenant]().Find(ctx, domain.TenantID)
	}
	if !db.IsNotFound(err) {
		return models.Tenant{}, err
	}

	code, ok := strings.CutSuffix(host, "."+baseDomain)
	if baseDomain == "" || !ok || code == "" || strings.Contains(code, ".") {
		return models.Tenant{}, &db.NotFoundError{Table: "tenants"}
	}
	return model.Query[models.Tenant]().Where("code", "=", code).First(ctx)
}

// Hosts lists every host that resolves to tenant: its subdomain of the base
// domain and its custom domains.
func Hosts(ctx context.Context, tenant models.Tenant) ([]string, error) {
	var hosts []string
	if base := ConfigFrom(ctx).BaseDomain; base != "" {
		hosts = append(hosts, tenant.Code+"."+base)
	}
	domains, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Get(Platform(ctx))
	if err != nil {
		return nil, err
	}
	for _, domain := range domains {
		hosts = append(hosts, domain.Host)
	}
	return hosts, nil
}

// Forget drops the cached lookups of tenant's hosts. Call it after changing
// the tenant's status, database or domains.
func Forget(ctx context.Context, tenant models.Tenant) error {
	hosts, err := Hosts(ctx, tenant)
	if err != nil {
		return err
	}
	return ForgetHosts(ctx, hosts...)
}

// ForgetHosts drops cached lookups by host, for when the tenant's domains are
// already gone, such as after deleting it.
func ForgetHosts(ctx context.Context, hosts ...string) error {
	for _, host := range hosts {
		if err := cache.Forget(ctx, hostKey(host)); err != nil {
			return err
		}
	}
	return nil
}
