package tasks

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/jobs"
)

type IndexQuery struct {
	Sort   string `json:"sort"`
	Dir    string `json:"dir"`
	Status string `json:"status"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Status, rule.In("", "open", "doing", "done")))
}

var sortableColumns = map[string]bool{
	"id":         true,
	"title":      true,
	"status":     true,
	"due_at":     true,
	"updated_at": true,
}

type TaskForm struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	DueAt       string `json:"due_at"`
}

func (f *TaskForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Description, rule.Max(5000)),
		rule.Field(&f.Status, rule.Required, rule.In("open", "doing", "done")),
		rule.Field(&f.DueAt, rule.Max(32), rule.Func(func(_ context.Context, field validation.Field) error {
			if _, err := parseDue(field.String()); err != nil {
				return field.Fail("The due date must be YYYY-MM-DD or an RFC 3339 time.")
			}
			return nil
		})),
	)
}

func parseDue(raw string) (time.Time, error) {
	if parsed, err := time.Parse("2006-01-02", raw); err == nil {
		return parsed, nil
	}
	return time.Parse(time.RFC3339, raw)
}

func (f *TaskForm) fill(task *Task) error {
	desc := f.Description
	task.Title = f.Title
	task.Description = &desc
	task.Status = f.Status
	if f.DueAt == "" {
		task.DueAt = nil
		return nil
	}
	parsed, err := parseDue(f.DueAt)
	if err != nil {
		return err
	}
	task.DueAt = &parsed
	return nil
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	sort, dir := normalizeSort(q.Sort, q.Dir)

	query := model.Query[Task]().With("user")
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	if dir == "asc" {
		query = query.OrderBy(sort).OrderBy("id")
	} else {
		query = query.OrderByDesc(sort).OrderByDesc("id")
	}

	tasks, err := query.Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/tasks/Index", inertia.Props{
		"tasks":      tasks.WithQueryString(),
		"sort":       sort,
		"dir":        dir,
		"status":     q.Status,
		"manage_all": authz.Can(r, "tasks.manage"),
	})
}

func normalizeSort(sort, dir string) (string, string) {
	if !sortableColumns[sort] {
		return "id", "desc"
	}
	if strings.EqualFold(dir, "asc") {
		return sort, "asc"
	}
	return sort, "desc"
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("admin/tasks/Form", inertia.Props{"task": nil})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[TaskForm]()
	if err != nil {
		return web.Fail(err)
	}
	authorID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}
	task := Task{UserID: authorID, Status: "open"}
	if err := form.fill(&task); err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &task); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "task.created", map[string]any{
		"id": task.ID, "title": task.Title, "status": task.Status,
	})
	r.Session().Flash("status", "Task created.")
	return web.RedirectRoute("tasks.index")
}

func Edit(r *web.Request) *web.Response {
	task, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/tasks/Form", inertia.Props{"task": task})
}

func Update(r *web.Request) *web.Response {
	task, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[TaskForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := form.fill(&task); err != nil {
		return web.Fail(err)
	}
	if err := model.Save(r, &task); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "task.updated", map[string]any{
		"id": task.ID, "title": task.Title, "status": task.Status,
	})
	r.Session().Flash("status", "Task updated.")
	return web.RedirectRoute("tasks.index")
}

func Destroy(r *web.Request) *web.Response {
	task, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	id, title := task.ID, task.Title
	if err := model.Delete(r, &task); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "task.deleted", map[string]any{"id": id, "title": title})
	r.Session().Flash("status", "Task deleted.")
	return web.RedirectRoute("tasks.index")
}

func owned(r *web.Request) (Task, error) {
	task, err := model.FromRoute[Task](r, "task")
	if err != nil {
		return task, err
	}
	if err := authz.Owns(r, task.UserID, "tasks.manage"); err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) {
			return task, err
		}
		return task, auth.Deny("You can only change your own tasks.")
	}
	return task, nil
}
