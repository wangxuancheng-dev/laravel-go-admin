package seclog

import (
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/internal/clocktz"
	"app/models"
)

// Filter narrows security logs. The console list, its CSV download and the
// queued export all read the same one, so a new filter reaches all three.
type Filter struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Tz    string `json:"tz"`
	Event string `json:"event"`
	Email string `json:"email"`
	IP    string `json:"ip"`
}

// Query returns the matching logs, newest first.
func (f Filter) Query() (*model.Builder[models.SecurityLog], error) {
	query := model.Query[models.SecurityLog]().With("user").OrderByDesc("id")
	if event := strings.TrimSpace(f.Event); event != "" {
		query = query.Where("event", "=", event)
	}
	if email := strings.TrimSpace(f.Email); email != "" {
		query = query.Where("email", "like", "%"+email+"%")
	}
	if ip := strings.TrimSpace(f.IP); ip != "" {
		query = query.Where("ip", "like", "%"+ip+"%")
	}
	return clocktz.WhereRange(query, "created_at", clocktz.Parse(f.Tz), f.From, f.To)
}

var CSVHeader = []string{"id", "event", "email", "ip", "user_agent", "meta", "created_at"}

func CSVRow(row models.SecurityLog) []string {
	email := deref(row.Email)
	if email == "" && row.User != nil {
		email = row.User.Email
	}
	return []string{
		strconv.FormatInt(row.ID, 10),
		row.Event,
		email,
		deref(row.IP),
		deref(row.UserAgent),
		deref(row.Meta),
		row.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
