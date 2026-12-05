package tenantoperations

import (
	"errors"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/features"
	"app/internal/queryutil"
	"app/jobs"
	"app/models"
)

var kinds = []string{
	models.OperationMigrate,
	models.OperationBackup,
	models.OperationRestore,
	models.OperationDelete,
	models.OperationMigrateStorage,
}

var statuses = []string{models.OperationQueued, models.OperationRunning, models.OperationSucceeded, models.OperationFailed}

type IndexQuery struct {
	Q      string `json:"q"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(50)),
		rule.Field(&q.Kind, rule.In(append([]string{""}, kinds...)...)),
		rule.Field(&q.Status, rule.In(append([]string{""}, statuses...)...)),
	)
}

// Index lists every tenant's operations, newest first. The history only
// grows, so it pages by cursor.
func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	query := model.Query[models.TenantOperation]().OrderByDesc("id")
	if code := strings.TrimSpace(q.Q); code != "" {
		query = query.WhereLike("tenant_code", "%"+queryutil.EscapeLike(code)+"%", false)
	}
	if q.Kind != "" {
		query = query.Where("kind", "=", q.Kind)
	}
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	page, err := query.CursorPaginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/operations/Index", inertia.Props{
		"operations": page.WithQueryString(),
		"q":          strings.TrimSpace(q.Q),
		"kind":       q.Kind,
		"status":     q.Status,
	})
}

type OperationForm struct {
	Kind   string `json:"kind"`
	Backup string `json:"backup"`
}

func (f *OperationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.Required, rule.In(kinds...)),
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

	queued, err := Start(r, tenant, form.Kind, form.Backup)
	if err != nil {
		return web.Fail(err)
	}
	if queued && form.Kind == models.OperationDelete {
		return web.RedirectRoute("platform.tenants.index")
	}
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}

// Start queues kind on tenant and flashes the outcome. A refusal the operator
// can act on, such as a busy tenant, is flashed rather than returned.
func Start(r *web.Request, tenant models.Tenant, kind, backup string) (bool, error) {
	if (kind == models.OperationBackup || kind == models.OperationRestore) && !features.TenantHas(r, &tenant, "backups") {
		inertia.Flash(r, "error", "Backups are not enabled for this plan.")
		return false, nil
	}

	_, err := jobs.StartTenantOperation(r, tenant, kind, backup, authz.User(r))
	switch {
	case errors.Is(err, jobs.ErrTenantBusy):
		inertia.Flash(r, "error", "Another operation on this tenant hasn't finished yet.")
		return false, nil
	case errors.Is(err, jobs.ErrTenantNotSuspended):
		inertia.Flash(r, "error", "Suspend the tenant first.")
		return false, nil
	case err != nil:
		return false, err
	}
	inertia.Flash(r, "status", "Operation queued.")
	return true, nil
}
