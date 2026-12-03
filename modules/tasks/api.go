package tasks

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/jobs"
)

func APIIndex(r *web.Request) *web.Response {
	tasks, err := model.Query[Task]().With("user").OrderByDesc("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(tasks)
}

func APIShow(r *web.Request) *web.Response {
	task, err := model.FromRoute[Task](r, "task")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Load(r, &task, "user"); err != nil {
		return web.Fail(err)
	}
	return web.JSON(task)
}

func APIStore(r *web.Request) *web.Response {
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
	return web.Created(task)
}

func APIUpdate(r *web.Request) *web.Response {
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
	return web.JSON(task)
}

func APIDestroy(r *web.Request) *web.Response {
	task, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	id, title := task.ID, task.Title
	if err := model.Delete(r, &task); err != nil {
		return web.Fail(err)
	}
	_ = jobs.DispatchWebhooks(r, "task.deleted", map[string]any{"id": id, "title": title})
	return web.NoContent()
}
