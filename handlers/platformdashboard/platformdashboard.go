package platformdashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Show(r *web.Request) *web.Response {
	tenants, err := model.Query[models.Tenant]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	ready, err := model.Query[models.Tenant]().Where("status", "=", models.TenantReady).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("platform/Dashboard", inertia.Props{
		"stats": map[string]int{"tenants": tenants, "ready": ready},
	})
}
