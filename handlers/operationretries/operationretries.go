// Package operationretries queues a failed tenant operation again.
package operationretries

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/tenantoperations"
	"app/models"
)

// Store queues a new run of a failed operation, with the same kind and, for
// a restore, the same backup.
func Store(r *web.Request) *web.Response {
	op, err := model.FromRoute[models.TenantOperation](r, "operation")
	if err != nil {
		return web.Fail(err)
	}
	if op.Status != models.OperationFailed {
		return web.Abort(http.StatusConflict)
	}
	tenant, err := model.Query[models.Tenant]().Find(r, op.TenantID)
	if db.IsNotFound(err) {
		inertia.Flash(r, "error", "The tenant no longer exists.")
		return web.Back()
	}
	if err != nil {
		return web.Fail(err)
	}

	backup := ""
	if op.Kind == models.OperationRestore && op.Backup != nil {
		backup = *op.Backup
	}
	if _, err := tenantoperations.Start(r, tenant, op.Kind, backup); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
