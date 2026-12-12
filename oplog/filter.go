package oplog

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/internal/clocktz"
	"app/models"
)

// Filter narrows operation logs. The console list, its CSV download and the
// queued export all read the same one, so a new filter reaches all three.
type Filter struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Tz     string `json:"tz"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Email  string `json:"email"`
	IP     string `json:"ip"`
	Status string `json:"status"`
}

// Query returns the matching logs, newest first.
func (f Filter) Query() (*model.Builder[models.OperationLog], error) {
	query := model.Query[models.OperationLog]().With("user").OrderByDesc("id")
	if method := strings.ToUpper(strings.TrimSpace(f.Method)); method != "" {
		query = query.Where("method", "=", method)
	}
	if path := strings.TrimSpace(f.Path); path != "" {
		query = query.Where("path", "like", "%"+path+"%")
	}
	if ip := strings.TrimSpace(f.IP); ip != "" {
		query = query.Where("ip", "like", "%"+ip+"%")
	}
	if status := strings.TrimSpace(f.Status); status != "" {
		n, err := strconv.ParseInt(status, 10, 64)
		if err != nil {
			return nil, errors.New("oplog: invalid status")
		}
		query = query.Where("status", "=", n)
	}
	if email := strings.TrimSpace(f.Email); email != "" {
		query = query.WhereRelation("user", "email", "like", "%"+email+"%")
	}
	return clocktz.WhereRange(query, "created_at", clocktz.Parse(f.Tz), f.From, f.To)
}

var CSVHeader = []string{"id", "method", "path", "status", "user_email", "ip", "created_at", "changes"}

func CSVRow(row models.OperationLog) []string {
	email := ""
	if row.User != nil {
		email = row.User.Email
	}
	return []string{
		strconv.FormatInt(row.ID, 10),
		row.Method,
		row.Path,
		strconv.FormatInt(row.Status, 10),
		email,
		deref(row.IP),
		row.CreatedAt.UTC().Format(time.RFC3339),
		deref(row.Changes),
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
