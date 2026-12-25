// Package domains serves the tenant console's self-service custom domain management.
package domains

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/internal/i18n"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
	"app/oplog"
)

var notPlatformHost = rule.Func(func(ctx context.Context, field validation.Field) error {
	host := strings.ToLower(field.String())
	cfg := tenancy.ConfigFrom(ctx)
	if cfg.IsPlatformHost(host) ||
		(cfg.BaseDomain != "" && (host == cfg.BaseDomain || strings.HasSuffix(host, "."+cfg.BaseDomain))) {
		return field.Fail("Use a domain outside the platform's own domains.")
	}
	return nil
})

type DomainForm struct {
	Host string `json:"host" transform:"lowercase"`
}

func (f *DomainForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Host,
			rule.Required,
			rule.Max(253),
			rule.Regex(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`),
			notPlatformHost,
		),
	)
}

func Index(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(http.StatusNotFound)
	}
	platform := tenancy.Platform(r)
	list, err := model.Query[models.TenantDomain]().
		Where("tenant_id", "=", tenant.ID).
		OrderByDesc("is_primary").
		OrderBy("id").
		Get(platform)
	if err != nil {
		return web.Fail(err)
	}
	cfg := tenancy.ConfigFrom(r)
	cnameTarget := ""
	if cfg.BaseDomain != "" {
		cnameTarget = tenant.Code + "." + cfg.BaseDomain
	}
	return inertia.Render("domains/Index", inertia.Props{
		"domains":      list,
		"limit":        quota.ForTenant(r, tenant)[quota.CustomDomains],
		"txt_prefix":   tenants.DomainTXTPrefix,
		"cname_target": cnameTarget,
	})
}

func Store(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[DomainForm]()
	if err != nil {
		return web.Fail(err)
	}
	platform := tenancy.Platform(r)
	host := strings.ToLower(strings.TrimSpace(form.Host))

	limit := quota.ForTenant(r, tenant)[quota.CustomDomains]
	if limit > 0 {
		count, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Count(platform)
		if err != nil {
			return web.Fail(err)
		}
		if int(count) >= limit {
			return i18n.Invalid(r, "host", "Custom domain limit reached for your plan.")
		}
	}

	taken, err := model.Query[models.TenantDomain]().Where("host", "=", host).Exists(platform)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return i18n.Invalid(r, "host", "That domain is already registered.")
	}

	if _, err := tenants.AddDomain(r, *tenant, host); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Domain added. Configure DNS and verify ownership.")
	return web.RedirectRoute("domains.index")
}

func Verify(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(http.StatusNotFound)
	}
	domain, err := loadTenantDomain(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	ok, err := tenants.VerifyDomain(r, &domain, *tenant)
	if err != nil {
		return web.Fail(err)
	}
	if ok {
		i18n.Flash(r, "status", "Domain verified.")
	} else {
		i18n.Flash(r, "error", "DNS verification failed. Check your TXT or CNAME record and try again.")
	}
	return web.RedirectRoute("domains.index")
}

func SetPrimary(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(http.StatusNotFound)
	}
	domain, err := loadTenantDomain(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !domain.IsVerified() {
		i18n.Flash(r, "error", "Verify the domain before setting it as primary.")
		return web.RedirectRoute("domains.index")
	}
	if err := tenants.SetPrimaryDomain(r, *tenant, domain.ID); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Primary domain updated.")
	return web.RedirectRoute("domains.index")
}

// PurposeForm is what a domain is set aside for.
type PurposeForm struct {
	Purpose string `json:"purpose"`
}

func (f *PurposeForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Purpose, rule.In("", models.DomainConsole, models.DomainPublic)))
}

func Update(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(http.StatusNotFound)
	}
	domain, err := loadTenantDomain(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[PurposeForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !domain.IsVerified() {
		return i18n.Invalid(r, "purpose", "Verify the domain before choosing what it serves.")
	}
	// Whoever changes this must still reach the console afterwards, so a
	// domain takes the console over only from a console opened on it.
	all, err := model.Query[models.TenantDomain]().Where("tenant_id", "=", tenant.ID).Get(tenancy.Platform(r))
	if err != nil {
		return web.Fail(err)
	}
	for i := range all {
		if all[i].ID == domain.ID {
			all[i].Purpose = form.Purpose
		}
	}
	if !tenancy.Allows(tenancy.HostPurpose(all, strings.ToLower(r.Hostname())), models.DomainConsole) {
		return i18n.Invalid(r, "purpose", "The address you are on would stop opening the console. Sign in on the domain that will serve it, then change this there.")
	}
	before := domain.Purpose
	if err := tenants.SetDomainPurpose(r, *tenant, &domain, form.Purpose); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{"purpose": before}, map[string]any{"purpose": form.Purpose})
	i18n.Flash(r, "status", "Domain updated.")
	return web.RedirectRoute("domains.index")
}

func Destroy(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(http.StatusNotFound)
	}
	domain, err := loadTenantDomain(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	if err := tenants.DeleteDomain(r, *tenant, &domain); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Domain removed.")
	return web.RedirectRoute("domains.index")
}

func loadTenantDomain(r *web.Request, tenantID int64) (models.TenantDomain, error) {
	platform := tenancy.Platform(r)
	return model.Query[models.TenantDomain]().
		Where("id", "=", r.PathValue("domain")).
		Where("tenant_id", "=", tenantID).
		First(platform)
}
