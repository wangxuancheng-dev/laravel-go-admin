package tasks

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/events"
	"app/internal/queryutil"
)

func APIIndex(r *web.Request) *web.Response {
	tasks, err := model.Query[Task]().With("user").OrderByDesc("id").Paginate(r, queryutil.Page(r, 15))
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
	events.Publish(r, Created{Task: task})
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
	events.Publish(r, Updated{Task: task})
	return web.JSON(task)
}

func APIDestroy(r *web.Request) *web.Response {
	task, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &task); err != nil {
		return web.Fail(err)
	}
	events.Publish(r, Deleted{Task: task})
	return web.NoContent()
}
