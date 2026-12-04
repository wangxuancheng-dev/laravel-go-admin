package tenants

import (
	"cmp"
	"log/slog"
	"slices"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/actions/tenants"
	"app/internal/features"
	"app/internal/tenancy"
	"app/models"
)

type TenantForm struct {
	Code          string   `json:"code" transform:"lowercase"`
	Name          string   `json:"name"`
	Domains       []string `json:"domains"`
	DatabaseURL   string   `json:"database_url"`
	AdminName     string   `json:"admin_name"`
	AdminEmail    string   `json:"admin_email" transform:"lowercase"`
	AdminPassword string   `json:"admin_password"`
}

func (f *TenantForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code,
			rule.Required,
			rule.Max(50),
			rule.Regex(`^[a-z0-9]+(-[a-z0-9]+)*$`),
			model.Unique[models.Tenant](),
		),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Domains, rule.Max(10), rule.Each(
			rule.Max(253),
			rule.Regex(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`),
			model.Unique[models.TenantDomain]("host"),
		)),
		rule.Field(&f.DatabaseURL, rule.Max(500), rule.Regex(`^(sqlite:|postgres://)`)),
		rule.Field(&f.AdminName, rule.Required, rule.Max(100)),
		rule.Field(&f.AdminEmail, rule.Required, rule.Email, rule.Max(150)),
		rule.Field(&f.AdminPassword, rule.Required, rule.Password, hash.Password),
	)
}

func Index(r *web.Request) *web.Response {
	page, err := model.Query[models.Tenant]().With("domains").OrderByDesc("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("platform/tenants/Index", inertia.Props{"tenants": page})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("platform/tenants/Form")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[TenantForm]()
	if err != nil {
		return web.Fail(err)
	}

	tenant, err := tenants.Create(r, tenants.Input{
		Code:        form.Code,
		Name:        form.Name,
		Domains:     uniqueHosts(form.Domains),
		DatabaseURL: form.DatabaseURL,
		Admin:       actions.UserInput{Name: form.AdminName, Email: form.AdminEmail, Password: form.AdminPassword},
	})
	if err != nil {
		slog.ErrorContext(r, "Tenant provisioning failed.", "code", form.Code, "error", err)
		return web.Invalid("database_url", "The tenant database couldn't be provisioned. Check the database URL; the details are in the server log.")
	}

	r.Session().Flash("status", "Tenant provisioned.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

func Show(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}

	tenant, err = model.Query[models.Tenant]().With("domains").Find(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}

	dsn, err := crypt.DecryptString(r, tenant.DatabaseURL)
	if err != nil {
		return web.Fail(err)
	}

	operations, err := model.Query[models.TenantOperation]().
		Where("tenant_id", "=", tenant.ID).
		OrderByDesc("id").
		Limit(20).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	backups, err := tenants.ListBackups(r, tenant.Code)
	if err != nil {
		return web.Fail(err)
	}

	cfg := tenancy.ConfigFrom(r)
	return inertia.Render("platform/tenants/Show", inertia.Props{
		"tenant":        tenant,
		"database_url":  tenancy.MaskURL(dsn),
		"operations":    operations,
		"backups":       backups,
		"plans":         features.Plans(),
		"features":      features.FeaturesFor(tenant.EffectivePlan(date.Now(r))),
		"impersonation": r.Session().Get("impersonation"),
		"backup_policy": map[string]any{
			"disk":    cmp.Or(cfg.BackupDisk, "local"),
			"keep":    cfg.BackupKeep,
			"daily":   cfg.BackupDaily,
			"encrypt": cfg.BackupEncrypt,
		},
	})
}

// uniqueHosts drops repeated hosts, keeping the first one as the primary domain.
func uniqueHosts(hosts []string) []string {
	var out []string
	for _, host := range hosts {
		if !slices.Contains(out, host) {
			out = append(out, host)
		}
	}
	return out
}
