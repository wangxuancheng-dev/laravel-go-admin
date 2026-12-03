package users

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func APIIndex(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().With("roles").OrderByDesc("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(users)
}

func APIShow(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &user, "roles"); err != nil {
		return web.Fail(err)
	}
	return web.JSON(user)
}
