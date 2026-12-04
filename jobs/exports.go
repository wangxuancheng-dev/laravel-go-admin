package jobs

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/actions"
	"app/internal/clocktz"
	"app/internal/tenancy"
	"app/models"
)

// ExportOperationLogs writes a CSV of operation logs for an export row.
type ExportOperationLogs struct {
	tenancy.ConsoleJob
	ExportID int64  `json:"export_id"`
	Day      string `json:"day"`
	Tz       string `json:"tz"`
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

	query := model.Query[models.OperationLog]().With("user").OrderByDesc("id").Limit(50000)
	if j.Day != "" {
		from, to, err := clocktz.DayRange(clocktz.Parse(j.Tz), j.Day)
		if err != nil {
			return failExport(ctx, &exp, err)
		}
		query = query.Where("created_at", ">=", from).Where("created_at", "<", to)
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
		if err := cw.Write([]string{
			strconv.FormatInt(row.ID, 10),
			row.Method,
			row.Path,
			strconv.FormatInt(row.Status, 10),
			email,
			ip,
			row.CreatedAt.UTC().Format(time.RFC3339),
			changes,
		}); err != nil {
			return failExport(ctx, &exp, err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return failExport(ctx, &exp, err)
	}

	name := fmt.Sprintf("operation-logs-%d.csv", exp.ID)
	scoped := tenancy.FilePath(ctx, "exports/"+name)
	if err := storage.Use("local").Put(ctx, scoped, buf.Bytes()); err != nil {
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
	_ = actions.NotifyUserPreferred(ctx, exp.UserID, models.NotifyExportReady, "Export ready", "Your operation logs export is ready to download.")
	return nil
}

func failExport(ctx context.Context, exp *models.Export, err error) error {
	msg := err.Error()
	_ = model.Update(ctx, exp, db.Values{"status": models.ExportFailed, "error": msg})
	return err
}
