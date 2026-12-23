package failedjobs

import (
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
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

type IndexQuery struct {
	Q          string `json:"q"`
	Queue      string `json:"queue"`
	Connection string `json:"connection"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Queue, rule.Max(100)),
		rule.Field(&q.Connection, rule.Max(100)),
	)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	term := strings.TrimSpace(q.Q)
	queueFilter := strings.TrimSpace(q.Queue)
	connectionFilter := strings.TrimSpace(q.Connection)

	store := queue.From(r).Failed()
	if store == nil {
		return inertia.Render("admin/failed-jobs/Index", inertia.Props{
			"jobs":        []failedJobRow{},
			"enabled":     false,
			"q":           term,
			"queue":       queueFilter,
			"connection":  connectionFilter,
			"queues":      []string{},
			"connections": []string{},
		})
	}
	jobs, err := store.All(r)
	if err != nil {
		return web.Fail(err)
	}

	queueSet := map[string]struct{}{}
	connectionSet := map[string]struct{}{}
	rows := make([]failedJobRow, 0, len(jobs))
	for _, job := range jobs {
		if !tenancy.OwnsFailedJob(r, job) {
			continue
		}
		name := job.Name()
		if job.Queue != "" {
			queueSet[job.Queue] = struct{}{}
		}
		if job.Connection != "" {
			connectionSet[job.Connection] = struct{}{}
		}
		if queueFilter != "" && job.Queue != queueFilter {
			continue
		}
		if connectionFilter != "" && job.Connection != connectionFilter {
			continue
		}
		if term != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(term)) &&
			!strings.Contains(strings.ToLower(job.Error), strings.ToLower(term)) {
			continue
		}
		rows = append(rows, failedJobRow{
			ID:         string(job.ID),
			Name:       name,
			Connection: job.Connection,
			Queue:      job.Queue,
			Error:      job.Error,
			FailedAt:   job.FailedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	return inertia.Render("admin/failed-jobs/Index", inertia.Props{
		"jobs":        rows,
		"enabled":     true,
		"q":           term,
		"queue":       queueFilter,
		"connection":  connectionFilter,
		"queues":      sortedKeys(queueSet),
		"connections": sortedKeys(connectionSet),
	})
}

func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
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
	i18n.Flash(r, "status", "Failed job queued for retry.")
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
	i18n.Flash(r, "status", "Failed job discarded.")
	return web.Redirect(tenancy.Path(r, "/failed-jobs"))
}
