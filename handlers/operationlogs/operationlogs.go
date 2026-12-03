package operationlogs

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"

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

func Export(r *web.Request) *web.Response {
	q, err := r.Query[Filter]()
	if err != nil {
		return web.Fail(err)
	}
	rows, err := exportRows(r, q)
	if err != nil {
		return web.Invalid("day", "The day must be YYYY-MM-DD.")
	}
	name := "operation-logs.csv"
	if q.Day != "" {
		name = fmt.Sprintf("operation-logs-%s.csv", q.Day)
	}
	return web.StreamDownload(name, func(w io.Writer) error {
		cw := csv.NewWriter(w)
		if err := cw.Write([]string{"id", "method", "path", "status", "user_email", "ip", "created_at"}); err != nil {
			return err
		}
		for _, row := range rows {
			email := ""
			if row.User != nil {
				email = row.User.Email
			}
			ip := ""
			if row.IP != nil {
				ip = *row.IP
			}
			if err := cw.Write([]string{
				strconv.FormatInt(row.ID, 10),
				row.Method,
				row.Path,
				strconv.FormatInt(row.Status, 10),
				email,
				ip,
				row.CreatedAt.UTC().Format(time.RFC3339),
			}); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	})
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

func exportRows(r *web.Request, q Filter) ([]models.OperationLog, error) {
	query := model.Query[models.OperationLog]().With("user").OrderByDesc("id").Limit(5000)
	if q.Day == "" {
		return query.Get(r)
	}
	from, to, err := clocktz.DayRange(clocktz.Parse(q.Tz), q.Day)
	if err != nil {
		return nil, fmt.Errorf("invalid day")
	}
	return query.Where("created_at", ">=", from).Where("created_at", "<", to).Get(r)
}
