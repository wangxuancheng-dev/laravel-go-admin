package users

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/queryutil"
	"app/internal/softdelete"
	"app/models"
)

func APIIndex(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).With("roles").OrderByDesc("id").Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(users)
}

func APIShow(r *web.Request) *web.Response {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).With("roles").FromRoute(r, "user")
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(user)
}
