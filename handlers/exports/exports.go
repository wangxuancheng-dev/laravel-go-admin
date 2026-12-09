package exports

import (
	"io"
	"path"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/events"
	"app/internal/clocktz"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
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
	user := models.CurrentUser(r)
	q := r.URL.Query()
	tz := string(clocktz.Parse(q.Get("tz")))
	exp := models.Export{
		UserID: user.ID,
		Kind:   models.ExportKindOperationLogs,
		Status: models.ExportQueued,
	}
	if err := model.Create(r, &exp); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.ExportOperationLogs{
		ExportID: exp.ID,
		From:     q.Get("from"),
		To:       q.Get("to"),
		Tz:       tz,
		Method:   q.Get("method"),
		Path:     q.Get("path"),
		Email:    q.Get("email"),
		IP:       q.Get("ip"),
		Status:   q.Get("status"),
	}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Export queued. You will be notified when it is ready.")
	return web.Redirect(tenancy.Path(r, "/exports"))
}

func StoreSecurityLogs(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	q := r.URL.Query()
	tz := string(clocktz.Parse(q.Get("tz")))
	exp := models.Export{
		UserID: user.ID,
		Kind:   models.ExportKindSecurityLogs,
		Status: models.ExportQueued,
	}
	if err := model.Create(r, &exp); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.ExportSecurityLogs{
		ExportID: exp.ID,
		From:     q.Get("from"),
		To:       q.Get("to"),
		Tz:       tz,
		Event:    q.Get("event"),
		Email:    q.Get("email"),
		IP:       q.Get("ip"),
	}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Export queued. You will be notified when it is ready.")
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
	scoped := tenancy.FilePath(r, path.Join("exports", rel))
	data, err := tenancy.PrivateDisk(r).Get(r, scoped)
	if err != nil {
		return web.Fail(err)
	}
	return web.StreamDownload(rel, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
