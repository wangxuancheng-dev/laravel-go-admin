// Package tasks is a second sample business module beyond articles.
package tasks

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/module"
	"app/internal/softdelete"
	"app/models"
)

var Module = module.Module{
	Name: "tasks",
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: "tasks.view", Name: "View tasks", Group: "Tasks", Roles: []string{"editor"}},
			{Slug: "tasks.create", Name: "Create tasks", Group: "Tasks", Roles: []string{"editor"}},
			{Slug: "tasks.update", Name: "Update tasks", Group: "Tasks", Roles: []string{"editor"}},
			{Slug: "tasks.delete", Name: "Delete tasks", Group: "Tasks"},
			{Slug: "tasks.manage", Name: "Manage everyone's tasks", Group: "Tasks"},
		},
		Menus: []module.MenuItem{
			{Title: "Tasks", Href: "/tasks", Icon: "ListTodo", Permission: "tasks.view", Section: "Content", Order: 220},
		},
		Migrations: []db.Migration{
			{Name: "2026_12_04_150000_create_tasks_table", Run: createTasksTable},
			{Name: "2026_12_05_231100_add_tasks_list_indexes", Run: addTasksListIndexes},
		},
		Routes:        routes,
		API:           apiRoutes,
		WebhookEvents: []string{Created{}.WebhookEvent(), Updated{}.WebhookEvent(), Deleted{}.WebhookEvent()},
	},
	Demo: demo,
}

func routes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "tasks.view"}).
		Get("/tasks", Index).Name("tasks.index")
	route.Middleware(authz.Permission{Slug: "tasks.create"}).Group(func(route *routing.Router) {
		route.Get("/tasks/create", Create).Name("tasks.create")
		route.Post("/tasks", Store).Name("tasks.store")
	})
	route.Middleware(authz.Permission{Slug: "tasks.update"}).Group(func(route *routing.Router) {
		route.Get("/tasks/{task}/edit", Edit).Name("tasks.edit")
		route.Put("/tasks/{task}", Update).Name("tasks.update")
		route.Post("/tasks/bulk-status", BulkStatus).Name("tasks.bulk-status")
	})
	route.Middleware(authz.Permission{Slug: "tasks.delete"}).Group(func(route *routing.Router) {
		route.Delete("/tasks/{task}", Destroy).Name("tasks.destroy")
		route.Post("/tasks/bulk-destroy", BulkDestroy).Name("tasks.bulk-destroy")
	})
}

func demo(ctx context.Context) error {
	exists, err := model.Query[Task]().Exists(ctx)
	if err != nil || exists {
		return err
	}
	author, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).OrderBy("id").First(ctx)
	if err != nil {
		return err
	}
	desc := "A sample task from the tasks module."
	return model.Create(ctx, &Task{
		UserID:      author.ID,
		Title:       "Welcome task",
		Description: &desc,
		Status:      "open",
	})
}

func apiRoutes(route *routing.Router) {
	route.Middleware(authz.Permission{Slug: "tasks.view"}).Group(func(route *routing.Router) {
		route.Get("/tasks", APIIndex)
		route.Get("/tasks/{task}", APIShow)
	})
	route.Middleware(authz.Permission{Slug: "tasks.create"}).
		Post("/tasks", APIStore)
	route.Middleware(authz.Permission{Slug: "tasks.update"}).
		Put("/tasks/{task}", APIUpdate)
	route.Middleware(authz.Permission{Slug: "tasks.delete"}).
		Delete("/tasks/{task}", APIDestroy)
}
