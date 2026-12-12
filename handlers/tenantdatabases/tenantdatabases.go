// Package tenantdatabases points a suspended tenant at another database.
package tenantdatabases

import (
	"errors"
	"log/slog"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/internal/i18n"
	"app/jobs"
	"app/models"
)

type Form struct {
	DatabaseURL string `json:"database_url"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DatabaseURL, rule.Required, rule.Max(500), rule.Regex(`^(sqlite:|postgres://|mysql://|mariadb://)`)),
	)
}

// Update re-points a suspended tenant, such as after a failover, once the new
// database answers and holds the tenant schema.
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
		return i18n.Invalid(r, "database_url", "tenants.operation_busy")
	}

	err = tenants.ChangeDatabase(r, &tenant, form.DatabaseURL)
	if errors.Is(err, tenants.ErrUnusableDatabase) {
		slog.WarnContext(r, "Tenant database change refused.", "tenant", tenant.Code, "error", err)
		return i18n.Invalid(r, "database_url", "tenants.db_unusable_target")
	}
	if errors.Is(err, tenants.ErrDatabaseInUse) {
		return i18n.Invalid(r, "database_url", "tenants.database_taken")
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "tenants.database_changed")
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
