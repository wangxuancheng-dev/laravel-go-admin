package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Show(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	roles, err := model.Query[models.Role]().Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/Dashboard", inertia.Props{
		"stats": map[string]int{"users": users, "roles": roles},
	})
}
