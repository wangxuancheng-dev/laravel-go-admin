package tasks

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/jobs"
)

type BulkIDs struct {
	IDs []int64 `json:"ids"`
}

func (f *BulkIDs) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(100)),
	)
}

type BulkStatusForm struct {
	IDs    []int64 `json:"ids"`
	Status string  `json:"status"`
}

func (f *BulkStatusForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(100)),
		rule.Field(&f.Status, rule.Required, rule.In("open", "doing", "done")),
	)
}

func BulkStatus(r *web.Request) *web.Response {
	form, err := r.Validate[BulkStatusForm]()
	if err != nil {
		return web.Fail(err)
	}

	tasks, err := actionable(r).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(tasks) == 0 {
		r.Session().Flash("status", "No matching tasks to update.")
		return web.RedirectRoute("tasks.index")
	}

	ids := taskIDs(tasks)
	if _, err := model.Query[Task]().WhereIn("id", ids).Update(r, db.Values{"status": form.Status}); err != nil {
		return web.Fail(err)
	}
	for _, task := range tasks {
		_ = jobs.DispatchWebhooks(r, "task.updated", map[string]any{
			"id": task.ID, "title": task.Title, "status": form.Status,
		})
	}

	r.Session().Flash("status", "Tasks updated.")
	return web.RedirectRoute("tasks.index")
}

func BulkDestroy(r *web.Request) *web.Response {
	form, err := r.Validate[BulkIDs]()
	if err != nil {
		return web.Fail(err)
	}

	tasks, err := actionable(r).WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(tasks) == 0 {
		r.Session().Flash("status", "No matching tasks to delete.")
		return web.RedirectRoute("tasks.index")
	}

	ids := taskIDs(tasks)
	if _, err := model.Query[Task]().WhereIn("id", ids).Delete(r); err != nil {
		return web.Fail(err)
	}
	for _, task := range tasks {
		_ = jobs.DispatchWebhooks(r, "task.deleted", map[string]any{"id": task.ID, "title": task.Title})
	}

	r.Session().Flash("status", "Tasks deleted.")
	return web.RedirectRoute("tasks.index")
}

func actionable(r *web.Request) *model.Builder[Task] {
	q := model.Query[Task]()
	if authz.Can(r, "tasks.manage") {
		return q
	}
	userID, err := authz.AuthorID(r)
	if err != nil {
		return q.Where("id", "=", 0)
	}
	return q.Where("user_id", "=", userID)
}

func taskIDs(tasks []Task) []int64 {
	ids := make([]int64, len(tasks))
	for i, task := range tasks {
		ids[i] = task.ID
	}
	return ids
}
