package users

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/softdelete"
	"app/models"
)

func APIIndex(r *web.Request) *web.Response {
	users, err := listUsers(r, IndexQuery{}).CursorPaginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(users.WithQueryString())
}

func APIShow(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).With("roles").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(user)
}
