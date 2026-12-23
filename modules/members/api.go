package members

import (
	"errors"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/i18n"
)

func APIIndex(r *web.Request) *web.Response {
	rows, err := model.Query[Member]().OrderByDesc("id").CursorPaginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(rows.WithQueryString())
}

func APIShow(r *web.Request) *web.Response {
	row, err := model.FromRoute[Member](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(row)
}

func APIStore(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	row, err := create(r, &form)
	if errors.Is(err, errLimit) {
		return i18n.Invalid(r, "name", "Your plan's limit is reached. Upgrade to add more.")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(row)
}

func APIUpdate(r *web.Request) *web.Response {
	row, err := model.FromRoute[Member](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	form := Form{memberID: row.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if err := update(r, &row, &form); err != nil {
		return web.Fail(err)
	}
	return web.JSON(row)
}

func APIDestroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[Member](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	if err := destroy(r, &row); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
