package jobs

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/internal/csvsafe"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/notifications"
	"app/oplog"
	"app/seclog"
)

// exportLimit caps a queued export; the direct CSV download stops at 5000.
// exportBatch is how many rows it reads at a time. Both are variables only
// so tests can make them small (SetExportLimitForTest).
var (
	exportLimit int64 = 50000
	exportBatch       = 1000
)

// SetExportLimitForTest shrinks the export row limit and batch size until
// restore is called.
func SetExportLimitForTest(limit int64, batch int) (restore func()) {
	oldLimit, oldBatch := exportLimit, exportBatch
	exportLimit, exportBatch = limit, batch
	return func() { exportLimit, exportBatch = oldLimit, oldBatch }
}

var exportOptions = queue.Options{Timeout: 10 * time.Minute, Tries: 2, UniqueFor: 30 * time.Minute}

// ExportOperationLogs writes a CSV of the operation logs Filter matches.
type ExportOperationLogs struct {
	tenancy.ConsoleJob
	ExportID int64        `json:"export_id"`
	Filter   oplog.Filter `json:"filter"`
}

func (ExportOperationLogs) JobOptions() queue.Options { return exportOptions }

func (j ExportOperationLogs) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant, strconv.FormatInt(j.ExportID, 10))
}

func (j ExportOperationLogs) Failed(ctx context.Context, err error) error {
	return exportFailed(ctx, j.ExportID, err)
}

func (j ExportOperationLogs) Handle(ctx context.Context) error {
	return runExport(ctx, j.ExportID, csvExport[models.OperationLog]{
		file: "operation-logs", what: i18n.Key("notify.export_operation_logs"),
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

func (j ExportSecurityLogs) UniqueID() string {
	return tenancy.UniqueKey(j.Tenant, strconv.FormatInt(j.ExportID, 10))
}

func (j ExportSecurityLogs) Failed(ctx context.Context, err error) error {
	return exportFailed(ctx, j.ExportID, err)
}

func (j ExportSecurityLogs) Handle(ctx context.Context) error {
	return runExport(ctx, j.ExportID, csvExport[models.SecurityLog]{
		file: "security-logs", what: i18n.Key("notify.export_security_logs"),
		query: j.Filter.Query, header: seclog.CSVHeader, row: seclog.CSVRow,
	})
}

// csvExport describes one kind of export; runExport does the rest.
type csvExport[T any] struct {
	file   string    // file name prefix, before -<export id>.csv
	what   i18n.Text // names the rows in the ready notice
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
	tmp, err := os.CreateTemp("", "export-*.csv")
	if err != nil {
		return failExport(ctx, &exp, err)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	rows, truncated, err := writeExportCSV(ctx, tmp, query, spec)
	if err == nil {
		_, err = tmp.Seek(0, io.SeekStart)
	}
	if err != nil {
		return failExport(ctx, &exp, err)
	}
	name := fmt.Sprintf("%s-%d.csv", spec.file, exp.ID)
	scoped := tenancy.FilePath(ctx, path.Join(models.ExportDir, name))
	if err := tenancy.PrivateDisk(ctx).WriteStream(ctx, scoped, tmp); err != nil {
		return failExport(ctx, &exp, err)
	}

	if err := model.Update(ctx, &exp, db.Values{
		"status":    models.ExportReady,
		"path":      name,
		"rows":      rows,
		"truncated": truncated,
		"error":     nil,
	}); err != nil {
		return err
	}
	exp.Status = models.ExportReady
	exp.Path = &name
	exp.Rows = rows
	exp.Truncated = truncated
	exp.Error = nil
	publishExport(ctx, exp)
	_ = actions.NotifyUser(ctx, exp.UserID, notifications.Notice{
		Type:  models.NotifyExportReady,
		Title: i18n.Key("notify.export_ready_title"),
		Body:  i18n.Key("notify.export_ready_body").With("what", spec.what),
	})
	return nil
}

// writeExportCSV writes up to exportLimit of query's rows, newest first, a
// batch at a time so a large export never holds every row; truncated says
// more rows matched than were written.
func writeExportCSV[T any](ctx context.Context, w io.Writer, query *model.Builder[T], spec csvExport[T]) (rows int64, truncated bool, err error) {
	cw, err := csvsafe.NewWriter(w, spec.header)
	if err != nil {
		return 0, false, err
	}
	for batch, err := range query.Reorder().ChunkByIDDesc(ctx, exportBatch) {
		if err != nil {
			return 0, false, err
		}
		for _, row := range batch {
			if rows == exportLimit {
				truncated = true
				break
			}
			if err := cw.Write(spec.row(row)...); err != nil {
				return 0, false, err
			}
			rows++
		}
		if truncated {
			break
		}
	}
	return rows, truncated, cw.Flush()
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
