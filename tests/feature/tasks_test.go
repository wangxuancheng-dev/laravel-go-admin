package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/modules/tasks"
)

func TestAdminCanCreateTask(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/tasks", url.Values{
		"title":       {"Ship webhooks"},
		"description": {"Finish outbound delivery"},
		"status":      {"open"},
	}).AssertRedirect("/tasks")

	client.AssertDatabaseHas("tasks", db.Values{"title": "Ship webhooks", "status": "open"})
}

func TestEditorCanViewTasks(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")
	client.ActingAs(&editor).Get("/tasks").AssertOK().AssertInertia("admin/tasks/Index")
}

func TestTasksIndexSortsByAllowlistedColumn(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	first := tasks.Task{UserID: admin.ID, Title: "Alpha task", Status: "open"}
	second := tasks.Task{UserID: admin.ID, Title: "Zulu task", Status: "open"}
	if err := model.Create(client.Context(), &first); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &second); err != nil {
		t.Fatal(err)
	}

	as.Get("/tasks?sort=title&dir=asc").AssertOK().AssertInertia("admin/tasks/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("sort", "title")
			props.Equals("dir", "asc")
		})

	as.Get("/tasks?sort=drop_table&dir=asc").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("sort", "id")
			props.Equals("dir", "desc")
		})
}

func TestAdminCanBulkUpdateAndDeleteTasks(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	a := tasks.Task{UserID: admin.ID, Title: "Bulk A", Status: "open"}
	b := tasks.Task{UserID: admin.ID, Title: "Bulk B", Status: "open"}
	if err := model.Create(client.Context(), &a); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &b); err != nil {
		t.Fatal(err)
	}

	as.PostJSON("/tasks/bulk-status", map[string]any{
		"ids": []int64{a.ID, b.ID}, "status": "done",
	}).AssertRedirect("/tasks")
	client.AssertDatabaseHas("tasks", db.Values{"id": a.ID, "status": "done"})
	client.AssertDatabaseHas("tasks", db.Values{"id": b.ID, "status": "done"})

	as.PostJSON("/tasks/bulk-destroy", map[string]any{
		"ids": []int64{a.ID, b.ID},
	}).AssertRedirect("/tasks")
	client.AssertDatabaseMissing("tasks", db.Values{"id": a.ID})
	client.AssertDatabaseMissing("tasks", db.Values{"id": b.ID})
}

func TestEditorBulkActionsOnlyOwnTasks(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")
	admin, err := model.Query[models.User]().Where("email", "=", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	own := tasks.Task{UserID: editor.ID, Title: "Mine", Status: "open"}
	theirs := tasks.Task{UserID: admin.ID, Title: "Theirs", Status: "open"}
	if err := model.Create(client.Context(), &own); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &theirs); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&editor).PostJSON("/tasks/bulk-status", map[string]any{
		"ids": []int64{own.ID, theirs.ID}, "status": "doing",
	}).AssertRedirect("/tasks")

	client.AssertDatabaseHas("tasks", db.Values{"id": own.ID, "status": "doing"})
	client.AssertDatabaseHas("tasks", db.Values{"id": theirs.ID, "status": "open"})
}

func TestTasksIndexFiltersByStatus(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	open := tasks.Task{UserID: admin.ID, Title: "Open one", Status: "open"}
	done := tasks.Task{UserID: admin.ID, Title: "Done one", Status: "done"}
	if err := model.Create(client.Context(), &open); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &done); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/tasks?status=done").AssertOK().AssertInertia("admin/tasks/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("status", "done")
			props.Has("tasks.data")
		})
}

func TestAPITasksCRUD(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	api := client.WithToken(issued.JSON[struct {
		Token string `json:"token"`
	}]().Token)

	created := api.PostJSON("/api/v1/tasks", map[string]any{
		"title": "API task", "description": "via API", "status": "open",
	}).AssertCreated()
	id := created.JSON[struct {
		ID int64 `json:"id"`
	}]().ID
	if id == 0 {
		t.Fatal("expected task id")
	}

	api.GetJSON("/api/v1/tasks").AssertOK()
	api.PutJSON("/api/v1/tasks/"+strconv.FormatInt(id, 10), map[string]any{
		"title": "API task", "description": "done soon", "status": "doing",
	}).AssertOK()
	api.DeleteJSON("/api/v1/tasks/" + strconv.FormatInt(id, 10)).AssertNoContent()
}

func TestBadTaskDueDateIsAValidationError(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Post("/tasks", url.Values{
		"title": {"Bad date"}, "status": {"open"}, "due_at": {"next tuesday"},
	}).AssertInvalid("due_at")
}
