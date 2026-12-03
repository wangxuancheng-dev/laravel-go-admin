package securitylogs

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Index(r *web.Request) *web.Response {
	logs, err := model.Query[models.SecurityLog]().
		With("user").
		OrderByDesc("id").
		Paginate(r, r.Page(30))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/security/Index", inertia.Props{"logs": logs})
}

func APIIndex(r *web.Request) *web.Response {
	logs, err := model.Query[models.SecurityLog]().
		With("user").
		OrderByDesc("id").
		Paginate(r, r.Page(30))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(logs)
}
