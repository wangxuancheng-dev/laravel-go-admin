package imports

import (
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/events"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
)

type UsersUpload struct {
	File *web.Upload `json:"file"`
}

func (f *UsersUpload) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.File, rule.Required, rule.File, rule.Extensions("csv"), rule.Max(jobs.MaxUsersCSVBytes>>10)))
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	rows, err := model.Query[models.ImportJob]().
		Where("user_id", "=", user.ID).
		OrderByDesc("id").
		Limit(20).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/imports/Index", inertia.Props{
		"imports": inertia.Live(rows, events.NewCsvJobUpdated(r, user.ID, events.CsvJobUpdated{})).
			Throttle(2 * time.Second),
	})
}

func StoreUsers(r *web.Request) *web.Response {
	form, err := r.Validate[UsersUpload]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	job := models.ImportJob{
		UserID: user.ID,
		Kind:   models.ImportKindUsers,
		Status: models.ImportQueued,
	}
	if err := model.Create(r, &job); err != nil {
		return web.Fail(err)
	}

	name := fmt.Sprintf("import-users-%d.csv", job.ID)
	scoped := tenancy.FilePath(r, path.Join(models.ImportDir, name))
	src, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, jobs.MaxUsersCSVBytes+1))
	if err != nil {
		return web.Fail(err)
	}
	if len(data) > jobs.MaxUsersCSVBytes {
		return i18n.Invalid(r, "file", "The file must not be greater than 10240 kilobytes.")
	}
	if err := tenancy.PrivateDisk(r).Put(r, scoped, data); err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &job, db.Values{"path": name}); err != nil {
		return web.Fail(err)
	}

	if _, err := tenancy.Dispatch(r, jobs.ImportUsers{ImportID: job.ID}); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Import queued. You will be notified when it finishes.")
	return web.Redirect(tenancy.Path(r, "/imports"))
}

func Download(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	job, err := model.FromRoute[models.ImportJob](r, "importJob")
	if err != nil {
		return web.Fail(err)
	}
	if job.UserID != user.ID {
		return web.Abort(403)
	}
	which := r.URL.Query().Get("file")
	var rel string
	if which == "errors" {
		if job.ErrorPath == nil || *job.ErrorPath == "" {
			return web.Abort(404)
		}
		rel = path.Base(*job.ErrorPath)
	} else {
		if job.Path == nil || *job.Path == "" {
			return web.Abort(404)
		}
		rel = path.Base(*job.Path)
	}
	scoped := tenancy.FilePath(r, path.Join(models.ImportDir, rel))
	data, err := tenancy.PrivateDisk(r).Get(r, scoped)
	if err != nil {
		return web.Fail(err)
	}
	if !strings.HasSuffix(rel, ".csv") {
		rel += ".csv"
	}
	return web.StreamDownload(rel, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
