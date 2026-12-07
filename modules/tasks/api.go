package tasks

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
)

func APIIndex(r *web.Request) *web.Response {
	tasks, err := listTasks(r, IndexQuery{}).CursorPaginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(tasks.WithQueryString())
}

func APIShow(r *web.Request) *web.Response {
	task, err := model.Query[Task]().Scope(authz.Visible[Task](r, "user_id")).FromRoute(r, "task")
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
	task, err := create(r, authorID, &form)
	if err != nil {
		return web.Fail(err)
	}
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
	if err := update(r, &task, &form); err != nil {
		return web.Fail(err)
	}
	return web.JSON(task)
}

func APIDestroy(r *web.Request) *web.Response {
	task, err := owned(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := destroy(r, &task); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
