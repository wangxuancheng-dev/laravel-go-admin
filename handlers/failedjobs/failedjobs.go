package failedjobs

import (
	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
)

type failedJobRow struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Connection string `json:"connection"`
	Queue      string `json:"queue"`
	Error      string `json:"error"`
	FailedAt   string `json:"failed_at"`
}

func Index(r *web.Request) *web.Response {
	store := queue.From(r).Failed()
	if store == nil {
		return inertia.Render("admin/failed-jobs/Index", inertia.Props{
			"jobs":    []failedJobRow{},
			"enabled": false,
		})
	}
	jobs, err := store.All(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]failedJobRow, 0, len(jobs))
	for _, job := range jobs {
		if !tenancy.OwnsFailedJob(r, job) {
			continue
		}
		rows = append(rows, failedJobRow{
			ID:         string(job.ID),
			Name:       job.Name(),
			Connection: job.Connection,
			Queue:      job.Queue,
			Error:      job.Error,
			FailedAt:   job.FailedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return inertia.Render("admin/failed-jobs/Index", inertia.Props{
		"jobs":    rows,
		"enabled": true,
	})
}

func Retry(r *web.Request) *web.Response {
	id := r.PathValue("job")
	store := queue.From(r).Failed()
	if store == nil {
		return web.Abort(404)
	}
	job, ok, err := store.Find(r, queue.JobID(id))
	if err != nil {
		return web.Fail(err)
	}
	if !ok || !tenancy.OwnsFailedJob(r, job) {
		return web.Abort(404)
	}
	if err := queue.Retry(r, job); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "failedjobs.retry_queued")
	return web.Redirect(tenancy.Path(r, "/failed-jobs"))
}

func Destroy(r *web.Request) *web.Response {
	id := r.PathValue("job")
	store := queue.From(r).Failed()
	if store == nil {
		return web.Abort(404)
	}
	job, ok, err := store.Find(r, queue.JobID(id))
	if err != nil {
		return web.Fail(err)
	}
	if !ok || !tenancy.OwnsFailedJob(r, job) {
		return web.Abort(404)
	}
	if _, err := store.Forget(r, job.ID); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "failedjobs.discarded")
	return web.Redirect(tenancy.Path(r, "/failed-jobs"))
}
