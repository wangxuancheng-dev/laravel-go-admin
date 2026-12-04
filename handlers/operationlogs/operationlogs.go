package operationlogs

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
	"app/internal/csvsafe"
	"app/models"
)

type Filter struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Day    string `json:"day"` // legacy single-day; used when from/to empty
	Tz     string `json:"tz"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Email  string `json:"email"`
	IP     string `json:"ip"`
	Status string `json:"status"`
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[Filter]()
	if err != nil {
		return web.Fail(err)
	}
	logs, err := filtered(r, q)
	if err != nil {
		return web.Invalid("from", "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.")
	}
	return inertia.Render("admin/logs/Index", inertia.Props{
		"logs":   logs,
		"from":   q.From,
		"to":     q.To,
		"day":    q.Day,
		"tz":     string(clocktz.Parse(q.Tz)),
		"method": q.Method,
		"path":   q.Path,
		"email":  q.Email,
		"ip":     q.IP,
		"status": q.Status,
	})
}

func APIIndex(r *web.Request) *web.Response {
	q, err := r.Query[Filter]()
	if err != nil {
		return web.Fail(err)
	}
	logs, err := filtered(r, q)
	if err != nil {
		return web.Invalid("from", "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.")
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
		return web.Invalid("from", "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.")
	}
	name := "operation-logs.csv"
	if label := rangeLabel(q); label != "" {
		name = fmt.Sprintf("operation-logs-%s.csv", label)
	}
	return web.StreamDownload(name, func(w io.Writer) error {
		cw := csv.NewWriter(w)
		if err := cw.Write([]string{"id", "method", "path", "status", "user_email", "ip", "created_at", "changes"}); err != nil {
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
			changes := ""
			if row.Changes != nil {
				changes = *row.Changes
			}
			if err := cw.Write(csvsafe.Row(
				strconv.FormatInt(row.ID, 10),
				row.Method,
				row.Path,
				strconv.FormatInt(row.Status, 10),
				email,
				ip,
				row.CreatedAt.UTC().Format(time.RFC3339),
				changes,
			)); err != nil {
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
	page, err := query.CursorPaginate(r, r.Page(20))
	if err != nil {
		return nil, err
	}
	return page.WithQueryString(), nil
}

func exportRows(r *web.Request, q Filter) ([]models.OperationLog, error) {
	query, err := applyFilter(q)
	if err != nil {
		return nil, err
	}
	return query.Limit(5000).Get(r)
}

func applyFilter(q Filter) (*model.Builder[models.OperationLog], error) {
	query := model.Query[models.OperationLog]().With("user").OrderByDesc("id")
	if method := strings.ToUpper(strings.TrimSpace(q.Method)); method != "" {
		query = query.Where("method", "=", method)
	}
	if path := strings.TrimSpace(q.Path); path != "" {
		query = query.Where("path", "like", "%"+path+"%")
	}
	if ip := strings.TrimSpace(q.IP); ip != "" {
		query = query.Where("ip", "like", "%"+ip+"%")
	}
	if status := strings.TrimSpace(q.Status); status != "" {
		n, err := strconv.ParseInt(status, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid status")
		}
		query = query.Where("status", "=", n)
	}
	if email := strings.TrimSpace(q.Email); email != "" {
		query = query.Join("users", "users.id", "=", "operation_logs.user_id").
			Where("users.email", "like", "%"+email+"%")
	}
	fromDay, toDay := q.From, q.To
	if fromDay == "" && toDay == "" && strings.TrimSpace(q.Day) != "" {
		fromDay, toDay = q.Day, q.Day
	}
	from, to, bounded, err := clocktz.DateRange(clocktz.Parse(q.Tz), fromDay, toDay)
	if err != nil {
		return nil, err
	}
	if bounded {
		if !from.IsZero() {
			query = query.Where("created_at", ">=", from)
		}
		if !to.IsZero() {
			query = query.Where("created_at", "<", to)
		}
	}
	return query, nil
}

func rangeLabel(q Filter) string {
	from, to := strings.TrimSpace(q.From), strings.TrimSpace(q.To)
	if from == "" && to == "" {
		return fileStamp(q.Day)
	}
	if from != "" && to != "" {
		if from == to {
			return fileStamp(from)
		}
		return fileStamp(from) + "_to_" + fileStamp(to)
	}
	if from != "" {
		return "from_" + fileStamp(from)
	}
	return "to_" + fileStamp(to)
}

func fileStamp(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, ":", "-")
	raw = strings.ReplaceAll(raw, "T", "_")
	raw = strings.ReplaceAll(raw, " ", "_")
	return raw
}
