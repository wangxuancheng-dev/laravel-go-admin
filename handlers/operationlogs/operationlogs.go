package operationlogs

import (
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/clocktz"
	"app/models"
)

type Filter struct {
	Day string `query:"day"`
	Tz  string `query:"tz"`
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[Filter]()
	if err != nil {
		return web.Fail(err)
	}
	logs, err := filtered(r, q)
	if err != nil {
		return web.Invalid("day", "The day must be YYYY-MM-DD.")
	}
	return inertia.Render("admin/logs/Index", inertia.Props{
		"logs": logs,
		"day":  q.Day,
		"tz":   string(clocktz.Parse(q.Tz)),
	})
}

func APIIndex(r *web.Request) *web.Response {
	q, err := r.Query[Filter]()
	if err != nil {
		return web.Fail(err)
	}
	logs, err := filtered(r, q)
	if err != nil {
		return web.Invalid("day", "The day must be YYYY-MM-DD.")
	}
	return web.JSON(logs)
}

func filtered(r *web.Request, q Filter) (any, error) {
	query := model.Query[models.OperationLog]().With("user").OrderByDesc("id")
	if q.Day == "" {
		return query.Paginate(r, r.Page(20))
	}
	from, to, err := clocktz.DayRange(clocktz.Parse(q.Tz), q.Day)
	if err != nil {
		return nil, fmt.Errorf("invalid day")
	}
	return query.Where("created_at", ">=", from).Where("created_at", "<", to).Paginate(r, r.Page(20))
}
