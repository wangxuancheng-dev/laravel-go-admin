package roles

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/softdelete"
	"app/models"
)

func APIIndex(r *web.Request) *web.Response {
	roles, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).With("permissions").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": roles})
}

func APIShow(r *web.Request) *web.Response {
	role, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).FromRoute(r, "role")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &role, "permissions"); err != nil {
		return web.Fail(err)
	}
	return web.JSON(role)
}
