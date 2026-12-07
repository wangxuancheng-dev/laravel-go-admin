package orders

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/queryutil"
)

type IndexQuery struct {
	Q      string `json:"q"`
	Status string `json:"status"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Status, rule.In("", StatusPending, StatusPaid, StatusFailed, StatusCancelled)),
	)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	query := model.Query[Order]().OrderByDesc("id")
	term := strings.TrimSpace(q.Q)
	if term != "" {
		query = queryutil.WhereStartsWith(r, query, term, "number")
	}
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	orders, err := query.Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/orders/Index", inertia.Props{
		"orders": orders.WithQueryString(),
		"q":      term,
		"status": q.Status,
	})
}

func Cancel(r *web.Request) *web.Response {
	order, err := model.FromRoute[Order](r, "order")
	if err != nil {
		return web.Fail(err)
	}
	if order.Status != StatusPending {
		inertia.Flash(r, "error", "Only a pending order can be cancelled.")
		return web.RedirectRoute("orders.index")
	}
	if err := cancel(r, &order); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Order cancelled.")
	return web.RedirectRoute("orders.index")
}
