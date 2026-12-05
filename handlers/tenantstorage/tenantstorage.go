// Package tenantstorage configures a suspended tenant's S3-compatible disk.
package tenantstorage

import (
	"errors"
	"log/slog"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
)

type Form struct {
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	URL       string `json:"url"`
	PathStyle bool   `json:"path_style"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Max(500)),
		rule.Field(&f.Region, rule.Max(64)),
		rule.Field(&f.Bucket, rule.Required, rule.Max(255)),
		rule.Field(&f.AccessKey, rule.Required, rule.Max(255)),
		rule.Field(&f.SecretKey, rule.Required, rule.Max(255)),
		rule.Field(&f.URL, rule.Max(500)),
	)
}

func (f *Form) config() tenancy.StorageConfig {
	return tenancy.NormalizeStorageConfig(tenancy.StorageConfig{
		Endpoint:  f.Endpoint,
		Region:    f.Region,
		Bucket:    f.Bucket,
		AccessKey: f.AccessKey,
		SecretKey: f.SecretKey,
		URL:       f.URL,
		PathStyle: f.PathStyle,
	})
}

// Update probes and saves storage for a suspended tenant.
func Update(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	if tenant.Status != models.TenantSuspended {
		return web.Abort(http.StatusConflict)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	busy, err := jobs.TenantBusy(r, tenant.ID)
	if err != nil {
		return web.Fail(err)
	}
	if busy {
		return web.Invalid("bucket", "Another operation on this tenant hasn't finished yet.")
	}

	err = tenants.ChangeStorage(r, &tenant, form.config())
	if errors.Is(err, tenants.ErrUnusableStorage) {
		slog.WarnContext(r, "Tenant storage change refused.", "tenant", tenant.Code, "error", err)
		return web.Invalid("bucket", "That storage can't be reached. The details are in the server log.")
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Tenant storage saved. Run migrate storage to copy existing files.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

// Destroy clears custom storage so the tenant uses shared platform disks again.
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
	if err := tenants.ClearStorage(r, &tenant); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Tenant storage cleared; shared platform disks are used again.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

// Probe checks the submitted settings without saving them.
func Probe(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	err = tenants.ProbeStorage(r, tenant.ID, form.config())
	if errors.Is(err, tenants.ErrUnusableStorage) {
		slog.WarnContext(r, "Tenant storage probe failed.", "tenant", tenant.Code, "error", err)
		inertia.Flash(r, "error", "That storage can't be reached. The details are in the server log.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Storage answered; read and write succeeded.")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
