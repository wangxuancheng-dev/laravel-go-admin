package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/internal/clocktz"
	"app/internal/csvsafe"
	"app/internal/tenancy"
	"app/models"
)

// ExportOperationLogs writes a CSV of operation logs for an export row.
type ExportOperationLogs struct {
	tenancy.ConsoleJob
	ExportID int64  `json:"export_id"`
	From     string `json:"from"`
	To       string `json:"to"`
	Tz       string `json:"tz"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Email    string `json:"email"`
	IP       string `json:"ip"`
	Status   string `json:"status"`
}

func (ExportOperationLogs) JobOptions() queue.Options {
	return queue.Options{Timeout: 10 * time.Minute, Tries: 2}
}

func (j ExportOperationLogs) Failed(ctx context.Context, err error) error {
	return tenancy.BindConsole(ctx, func(ctx context.Context) error {
		exp, findErr := model.Query[models.Export]().Find(ctx, j.ExportID)
		if findErr != nil {
			return nil
		}
		_ = failExport(ctx, &exp, err)
		return nil
	})
}

func (j ExportOperationLogs) Handle(ctx context.Context) error {
	exp, err := model.Query[models.Export]().Find(ctx, j.ExportID)
	if err != nil {
		if db.IsNotFound(err) {
			return queue.Delete()
		}
		return err
	}
	_ = model.Update(ctx, &exp, db.Values{"status": models.ExportRunning})
	exp.Status = models.ExportRunning
	publishExport(ctx, exp)

	query := model.Query[models.OperationLog]().With("user").OrderByDesc("id").Limit(50000)
	if method := strings.ToUpper(strings.TrimSpace(j.Method)); method != "" {
		query = query.Where("method", "=", method)
	}
	if path := strings.TrimSpace(j.Path); path != "" {
		query = query.Where("path", "like", "%"+path+"%")
	}
	if ip := strings.TrimSpace(j.IP); ip != "" {
		query = query.Where("ip", "like", "%"+ip+"%")
	}
	if status := strings.TrimSpace(j.Status); status != "" {
		n, err := strconv.ParseInt(status, 10, 64)
		if err != nil {
			return failExport(ctx, &exp, fmt.Errorf("invalid status"))
		}
		query = query.Where("status", "=", n)
	}
	if email := strings.TrimSpace(j.Email); email != "" {
		query = query.Join("users", "users.id", "=", "operation_logs.user_id").
			Where("users.email", "like", "%"+email+"%")
	}
	from, to, bounded, err := clocktz.DateRange(clocktz.Parse(j.Tz), j.From, j.To)
	if err != nil {
		return failExport(ctx, &exp, err)
	}
	if bounded {
		if !from.IsZero() {
			query = query.Where("created_at", ">=", from)
		}
		if !to.IsZero() {
			query = query.Where("created_at", "<", to)
		}
	}
	rows, err := query.Get(ctx)
	if err != nil {
		return failExport(ctx, &exp, err)
	}

	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	if err := cw.Write([]string{"id", "method", "path", "status", "user_email", "ip", "created_at", "changes"}); err != nil {
		return failExport(ctx, &exp, err)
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
			return failExport(ctx, &exp, err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return failExport(ctx, &exp, err)
	}

	name := fmt.Sprintf("operation-logs-%d.csv", exp.ID)
	scoped := tenancy.FilePath(ctx, "exports/"+name)
	if err := tenancy.PrivateDisk(ctx).Put(ctx, scoped, buf.Bytes()); err != nil {
		return failExport(ctx, &exp, err)
	}

	if err := model.Update(ctx, &exp, db.Values{
		"status": models.ExportReady,
		"path":   name,
		"rows":   int64(len(rows)),
		"error":  nil,
	}); err != nil {
		return err
	}
	exp.Status = models.ExportReady
	exp.Path = &name
	exp.Rows = int64(len(rows))
	exp.Error = nil
	publishExport(ctx, exp)
	_ = actions.NotifyUserPreferred(ctx, exp.UserID, models.NotifyExportReady, "Export ready", "Your operation logs export is ready to download.")
	return nil
}

func failExport(ctx context.Context, exp *models.Export, err error) error {
	msg := err.Error()
	_ = model.Update(ctx, exp, db.Values{"status": models.ExportFailed, "error": msg})
	exp.Status = models.ExportFailed
	exp.Error = &msg
	publishExport(ctx, *exp)
	return err
}

// ExportSecurityLogs writes a CSV of security logs for an export row.
type ExportSecurityLogs struct {
	tenancy.ConsoleJob
	ExportID int64  `json:"export_id"`
	From     string `json:"from"`
	To       string `json:"to"`
	Tz       string `json:"tz"`
	Event    string `json:"event"`
	Email    string `json:"email"`
	IP       string `json:"ip"`
}

func (ExportSecurityLogs) JobOptions() queue.Options {
	return queue.Options{Timeout: 10 * time.Minute, Tries: 2}
}

func (j ExportSecurityLogs) Failed(ctx context.Context, err error) error {
	return tenancy.BindConsole(ctx, func(ctx context.Context) error {
		exp, findErr := model.Query[models.Export]().Find(ctx, j.ExportID)
		if findErr != nil {
			return nil
		}
		_ = failExport(ctx, &exp, err)
		return nil
	})
}

func (j ExportSecurityLogs) Handle(ctx context.Context) error {
	exp, err := model.Query[models.Export]().Find(ctx, j.ExportID)
	if err != nil {
		if db.IsNotFound(err) {
			return queue.Delete()
		}
		return err
	}
	_ = model.Update(ctx, &exp, db.Values{"status": models.ExportRunning})
	exp.Status = models.ExportRunning
	publishExport(ctx, exp)

	query := model.Query[models.SecurityLog]().With("user").OrderByDesc("id").Limit(50000)
	if event := strings.TrimSpace(j.Event); event != "" {
		query = query.Where("event", "=", event)
	}
	if email := strings.TrimSpace(j.Email); email != "" {
		query = query.Where("email", "like", "%"+email+"%")
	}
	if ip := strings.TrimSpace(j.IP); ip != "" {
		query = query.Where("ip", "like", "%"+ip+"%")
	}
	from, to, bounded, err := clocktz.DateRange(clocktz.Parse(j.Tz), j.From, j.To)
	if err != nil {
		return failExport(ctx, &exp, err)
	}
	if bounded {
		if !from.IsZero() {
			query = query.Where("created_at", ">=", from)
		}
		if !to.IsZero() {
			query = query.Where("created_at", "<", to)
		}
	}
	rows, err := query.Get(ctx)
	if err != nil {
		return failExport(ctx, &exp, err)
	}

	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	if err := cw.Write([]string{"id", "event", "email", "ip", "user_agent", "meta", "created_at"}); err != nil {
		return failExport(ctx, &exp, err)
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
		if err := cw.Write(csvsafe.Row(
			strconv.FormatInt(row.ID, 10),
			row.Event,
			email,
			ip,
			ua,
			meta,
			row.CreatedAt.UTC().Format(time.RFC3339),
		)); err != nil {
			return failExport(ctx, &exp, err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return failExport(ctx, &exp, err)
	}

	name := fmt.Sprintf("security-logs-%d.csv", exp.ID)
	scoped := tenancy.FilePath(ctx, "exports/"+name)
	if err := tenancy.PrivateDisk(ctx).Put(ctx, scoped, buf.Bytes()); err != nil {
		return failExport(ctx, &exp, err)
	}
	if err := model.Update(ctx, &exp, db.Values{
		"status": models.ExportReady,
		"path":   name,
		"rows":   int64(len(rows)),
		"error":  nil,
	}); err != nil {
		return err
	}
	exp.Status = models.ExportReady
	exp.Path = &name
	exp.Rows = int64(len(rows))
	exp.Error = nil
	publishExport(ctx, exp)
	_ = actions.NotifyUserPreferred(ctx, exp.UserID, models.NotifyExportReady, "Export ready", "Your security logs export is ready to download.")
	return nil
}
