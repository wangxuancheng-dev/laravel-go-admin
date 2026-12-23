package orders

import (
	"context"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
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

func (q *IndexQuery) query(ctx context.Context) *model.Builder[Order] {
	query := model.Query[Order]()
	if term := strings.TrimSpace(q.Q); term != "" {
		query = queryutil.WhereStartsWith(ctx, query, term, "number")
	}
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	return query
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	orders, err := q.query(r).OrderByDesc("id").CursorPaginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/orders/Index", inertia.Props{
		"orders": orders.WithQueryString(),
		"total": queryutil.CursorTotal(r, "orders", func(ctx context.Context) (int, error) {
			return q.query(ctx).Count(ctx)
		}),
		"q":      strings.TrimSpace(q.Q),
		"status": q.Status,
	})
}

func Cancel(r *web.Request) *web.Response {
	order, err := model.FromRoute[Order](r, "order")
	if err != nil {
		return web.Fail(err)
	}
	if order.Status != StatusPending {
		i18n.Flash(r, "error", "Only a pending order can be cancelled.")
		return web.RedirectRoute("orders.index")
	}
	if err := cancel(r, &order); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Order cancelled.")
	return web.RedirectRoute("orders.index")
}
