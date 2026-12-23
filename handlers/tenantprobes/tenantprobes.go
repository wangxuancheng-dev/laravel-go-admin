// Package tenantprobes checks whether a tenant's database can be reached.
package tenantprobes

import (
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/internal/i18n"
	"app/models"
)

// Store probes the tenant's database on a connection of its own, so a pending
// or suspended tenant can be checked before it serves again.
func Store(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	took, err := tenants.Probe(r, tenant)
	if errors.Is(err, tenants.ErrUnusableDatabase) {
		slog.WarnContext(r, "Tenant database probe failed.", "tenant", tenant.Code, "error", err)
		i18n.Flash(r, "error", "The database can't be reached or holds no tenant schema. The details are in the server log.")
		return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.FlashText(r, "status", i18n.Key("The database answered in :took.").With("took", i18n.Duration(max(took, time.Millisecond))))
	return web.RedirectRoute("platform.tenants.show", "tenant", tenant.ID)
}
