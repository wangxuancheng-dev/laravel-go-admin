package securitylogs

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/clocktz"
	"app/models"
)

type Filter struct {
	Day   string `query:"day"`
	Tz    string `query:"tz"`
	Event string `query:"event"`
	Email string `query:"email"`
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
	return inertia.Render("admin/security/Index", inertia.Props{
		"logs":  logs,
		"day":   q.Day,
		"tz":    string(clocktz.Parse(q.Tz)),
		"event": q.Event,
		"email": q.Email,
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
	name := "security-logs.csv"
	if q.Day != "" {
		name = fmt.Sprintf("security-logs-%s.csv", q.Day)
	}
	return web.StreamDownload(name, func(w io.Writer) error {
		cw := csv.NewWriter(w)
		if err := cw.Write([]string{"id", "event", "email", "ip", "user_agent", "meta", "created_at"}); err != nil {
			return err
		}
		for _, row := range rows {
			email := ""
			if row.Email != nil {
				email = *row.Email
			} else if row.User != nil {
				email = row.User.Email
			}
			ip := ""
			if row.IP != nil {
				ip = *row.IP
			}
			ua := ""
			if row.UserAgent != nil {
				ua = *row.UserAgent
			}
			meta := ""
			if row.Meta != nil {
				meta = *row.Meta
			}
			if err := cw.Write([]string{
				strconv.FormatInt(row.ID, 10),
				row.Event,
				email,
				ip,
				ua,
				meta,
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
	query, err := applyFilter(q)
	if err != nil {
		return nil, err
	}
	return query.Paginate(r, r.Page(30))
}

func exportRows(r *web.Request, q Filter) ([]models.SecurityLog, error) {
	query, err := applyFilter(q)
	if err != nil {
		return nil, err
	}
	return query.Limit(5000).Get(r)
}

func applyFilter(q Filter) (*model.Builder[models.SecurityLog], error) {
	query := model.Query[models.SecurityLog]().With("user").OrderByDesc("id")
	if event := strings.TrimSpace(q.Event); event != "" {
		query = query.Where("event", "=", event)
	}
	if email := strings.TrimSpace(q.Email); email != "" {
		query = query.Where("email", "like", "%"+email+"%")
	}
	if q.Day == "" {
		return query, nil
	}
	from, to, err := clocktz.DayRange(clocktz.Parse(q.Tz), q.Day)
	if err != nil {
		return nil, fmt.Errorf("invalid day")
	}
	return query.Where("created_at", ">=", from).Where("created_at", "<", to), nil
}
