package exports

import (
	"io"
	"path"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/events"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/oplog"
	"app/seclog"
)

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	rows, err := model.Query[models.Export]().
		Where("user_id", "=", user.ID).
		OrderByDesc("id").
		Limit(20).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/exports/Index", inertia.Props{
		"exports": inertia.Live(rows, events.NewCsvJobUpdated(r, user.ID, events.CsvJobUpdated{})).
			Throttle(2 * time.Second),
	})
}

func StoreOperationLogs(r *web.Request) *web.Response {
	filter, err := r.Query[oplog.Filter]()
	if err != nil {
		return web.Fail(err)
	}
	return queueExport(r, models.ExportKindOperationLogs, func(id int64) any {
		return jobs.ExportOperationLogs{ExportID: id, Filter: filter}
	})
}

func StoreSecurityLogs(r *web.Request) *web.Response {
	filter, err := r.Query[seclog.Filter]()
	if err != nil {
		return web.Fail(err)
	}
	return queueExport(r, models.ExportKindSecurityLogs, func(id int64) any {
		return jobs.ExportSecurityLogs{ExportID: id, Filter: filter}
	})
}

// queueExport records a queued export of kind for the current user and
// dispatches the job job builds for it.
func queueExport(r *web.Request, kind string, job func(exportID int64) any) *web.Response {
	exp := models.Export{
		UserID: models.CurrentUser(r).ID,
		Kind:   kind,
		Status: models.ExportQueued,
	}
	if err := model.Create(r, &exp); err != nil {
		return web.Fail(err)
	}
	if _, err := tenancy.Dispatch(r, job(exp.ID)); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Export queued. You will be notified when it is ready.")
	return web.Redirect(tenancy.Path(r, "/exports"))
}

func Download(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	exp, err := model.FromRoute[models.Export](r, "export")
	if err != nil {
		return web.Fail(err)
	}
	if exp.UserID != user.ID {
		return web.Abort(403)
	}
	if exp.Status != models.ExportReady || exp.Path == nil || *exp.Path == "" {
		return web.Abort(404)
	}
	rel := path.Base(*exp.Path)
	scoped := tenancy.FilePath(r, path.Join(models.ExportDir, rel))
	data, err := tenancy.PrivateDisk(r).Get(r, scoped)
	if err != nil {
		return web.Fail(err)
	}
	return web.StreamDownload(rel, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
