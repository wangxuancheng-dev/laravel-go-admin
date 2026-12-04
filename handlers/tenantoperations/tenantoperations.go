package tenantoperations

import (
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/features"
	"app/jobs"
	"app/models"
)

type OperationForm struct {
	Kind   string `json:"kind"`
	Backup string `json:"backup"`
}

func (f *OperationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.Required, rule.In(
			models.OperationMigrate, models.OperationBackup, models.OperationRestore, models.OperationDelete,
		)),
		rule.Field(&f.Backup, rule.When(f.Kind == models.OperationRestore, rule.Required), rule.Max(100)),
	)
}

// Store queues a migrate, backup, restore or delete operation on the tenant.
func Store(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[OperationForm]()
	if err != nil {
		return web.Fail(err)
	}
	if (form.Kind == models.OperationBackup || form.Kind == models.OperationRestore) &&
		!features.TenantHas(&tenant, "backups", date.Now(r)) {
		r.Session().Flash("status", "Backups are not enabled for this plan.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}

	_, err = jobs.StartTenantOperation(r, tenant, form.Kind, form.Backup, authz.User(r))
	if errors.Is(err, jobs.ErrTenantBusy) {
		r.Session().Flash("status", "Another operation on this tenant hasn't finished yet.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}
	if errors.Is(err, jobs.ErrTenantNotSuspended) {
		r.Session().Flash("status", "Suspend the tenant first.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Flash("status", "Operation queued.")
	if form.Kind == models.OperationDelete {
		return web.RedirectRoute("platform.tenants.index")
	}
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
