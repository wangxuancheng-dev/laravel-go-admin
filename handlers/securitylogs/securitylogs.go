package securitylogs

import (
	"fmt"
	"io"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/clocktz"
	"app/internal/csvsafe"
	"app/internal/i18n"
	"app/models"
	"app/seclog"
)

func Index(r *web.Request) *web.Response {
	q, err := r.Query[seclog.Filter]()
	if err != nil {
		return web.Fail(err)
	}
	logs, err := filtered(r, q)
	if err != nil {
		return i18n.Invalid(r, "from", "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.")
	}
	return inertia.Render("admin/security/Index", inertia.Props{
		"logs":   logs,
		"from":   q.From,
		"to":     q.To,
		"tz":     string(clocktz.Parse(q.Tz)),
		"event":  q.Event,
		"email":  q.Email,
		"ip":     q.IP,
		"events": models.SecEvents,
	})
}

func APIIndex(r *web.Request) *web.Response {
	q, err := r.Query[seclog.Filter]()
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
	q, err := r.Query[seclog.Filter]()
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
	name := "security-logs.csv"
	if label := clocktz.RangeLabel(q.From, q.To); label != "" {
		name = fmt.Sprintf("security-logs-%s.csv", label)
	}
	return web.StreamDownload(name, func(w io.Writer) error {
		return csvsafe.Write(w, seclog.CSVHeader, rows, seclog.CSVRow)
	})
}

func filtered(r *web.Request, q seclog.Filter) (any, error) {
	query, err := q.Query()
	if err != nil {
		return nil, err
	}
	page, err := query.CursorPaginate(r, r.Page(30))
	if err != nil {
		return nil, err
	}
	return page.WithQueryString(), nil
}
