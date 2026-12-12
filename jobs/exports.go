package jobs

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/internal/csvsafe"
	"app/internal/tenancy"
	"app/models"
	"app/oplog"
	"app/seclog"
)

// exportLimit caps a queued export; the direct CSV download stops at 5000.
const exportLimit = 50000

var exportOptions = queue.Options{Timeout: 10 * time.Minute, Tries: 2}

// ExportOperationLogs writes a CSV of the operation logs Filter matches.
type ExportOperationLogs struct {
	tenancy.ConsoleJob
	ExportID int64        `json:"export_id"`
	Filter   oplog.Filter `json:"filter"`
}

func (ExportOperationLogs) JobOptions() queue.Options { return exportOptions }

func (j ExportOperationLogs) Failed(ctx context.Context, err error) error {
	return exportFailed(ctx, j.ExportID, err)
}

func (j ExportOperationLogs) Handle(ctx context.Context) error {
	return runExport(ctx, j.ExportID, csvExport[models.OperationLog]{
		file: "operation-logs", what: "operation logs",
		query: j.Filter.Query, header: oplog.CSVHeader, row: oplog.CSVRow,
	})
}

// ExportSecurityLogs writes a CSV of the security logs Filter matches.
type ExportSecurityLogs struct {
	tenancy.ConsoleJob
	ExportID int64         `json:"export_id"`
	Filter   seclog.Filter `json:"filter"`
}

func (ExportSecurityLogs) JobOptions() queue.Options { return exportOptions }

func (j ExportSecurityLogs) Failed(ctx context.Context, err error) error {
	return exportFailed(ctx, j.ExportID, err)
}

func (j ExportSecurityLogs) Handle(ctx context.Context) error {
	return runExport(ctx, j.ExportID, csvExport[models.SecurityLog]{
		file: "security-logs", what: "security logs",
		query: j.Filter.Query, header: seclog.CSVHeader, row: seclog.CSVRow,
	})
}

// csvExport describes one kind of export; runExport does the rest.
type csvExport[T any] struct {
	file   string // file name prefix, before -<export id>.csv
	what   string // names the rows in the ready notice
	query  func() (*model.Builder[T], error)
	header []string
	row    func(T) []string
}

func runExport[T any](ctx context.Context, exportID int64, spec csvExport[T]) error {
	exp, err := model.Query[models.Export]().Find(ctx, exportID)
	if err != nil {
		if db.IsNotFound(err) {
			return queue.Delete()
		}
		return err
	}
	_ = model.Update(ctx, &exp, db.Values{"status": models.ExportRunning})
	exp.Status = models.ExportRunning
	publishExport(ctx, exp)

	query, err := spec.query()
	if err != nil {
		return failExport(ctx, &exp, err)
	}
	rows, err := query.Limit(exportLimit).Get(ctx)
	if err != nil {
		return failExport(ctx, &exp, err)
	}
	var buf bytes.Buffer
	if err := csvsafe.Write(&buf, spec.header, rows, spec.row); err != nil {
		return failExport(ctx, &exp, err)
	}
	name := fmt.Sprintf("%s-%d.csv", spec.file, exp.ID)
	scoped := tenancy.FilePath(ctx, path.Join(models.ExportDir, name))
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
	_ = actions.NotifyUserPreferred(ctx, exp.UserID, models.NotifyExportReady, "Export ready",
		fmt.Sprintf("Your %s export is ready to download.", spec.what))
	return nil
}

func exportFailed(ctx context.Context, exportID int64, err error) error {
	return tenancy.BindConsole(ctx, func(ctx context.Context) error {
		exp, findErr := model.Query[models.Export]().Find(ctx, exportID)
		if findErr != nil {
			return nil
		}
		_ = failExport(ctx, &exp, err)
		return nil
	})
}

func failExport(ctx context.Context, exp *models.Export, err error) error {
	msg := err.Error()
	_ = model.Update(ctx, exp, db.Values{"status": models.ExportFailed, "error": msg})
	exp.Status = models.ExportFailed
	exp.Error = &msg
	publishExport(ctx, *exp)
	return err
}
