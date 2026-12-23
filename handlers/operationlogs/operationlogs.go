package operationlogs

import (
	"fmt"
	"io"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/clocktz"
	"app/internal/csvsafe"
	"app/internal/i18n"
	"app/oplog"
)

func Index(r *web.Request) *web.Response {
	q, err := r.Query[oplog.Filter]()
	if err != nil {
		return web.Fail(err)
	}
	logs, err := filtered(r, q)
	if err != nil {
		return i18n.Invalid(r, "from", "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.")
	}
	return inertia.Render("admin/logs/Index", inertia.Props{
		"logs":   logs,
		"from":   q.From,
		"to":     q.To,
		"tz":     string(clocktz.Parse(q.Tz)),
		"method": q.Method,
		"path":   q.Path,
		"email":  q.Email,
		"ip":     q.IP,
		"status": q.Status,
	})
}

func APIIndex(r *web.Request) *web.Response {
	q, err := r.Query[oplog.Filter]()
	if err != nil {
		return web.Fail(err)
	}
	logs, err := filtered(r, q)
	if err != nil {
		return i18n.Invalid(r, "from", "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.")
	}
	return web.JSON(logs)
}

func Export(r *web.Request) *web.Response {
	q, err := r.Query[oplog.Filter]()
	if err != nil {
		return web.Fail(err)
	}
	query, err := q.Query()
	if err != nil {
		return i18n.Invalid(r, "from", "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.")
	}
	rows, err := query.Limit(5000).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	name := "operation-logs.csv"
	if label := clocktz.RangeLabel(q.From, q.To); label != "" {
		name = fmt.Sprintf("operation-logs-%s.csv", label)
	}
	return web.StreamDownload(name, func(w io.Writer) error {
		return csvsafe.Write(w, oplog.CSVHeader, rows, oplog.CSVRow)
	})
}

func filtered(r *web.Request, q oplog.Filter) (any, error) {
	query, err := q.Query()
	if err != nil {
		return nil, err
	}
	page, err := query.CursorPaginate(r, r.Page(20))
	if err != nil {
		return nil, err
	}
	return page.WithQueryString(), nil
}
