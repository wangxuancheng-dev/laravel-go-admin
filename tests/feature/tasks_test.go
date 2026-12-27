package feature_test

import (
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/modules/tasks"
)

func TestAdminCanCreateTask(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/tasks", url.Values{
		"title":       {"Ship webhooks"},
		"description": {"Finish outbound delivery"},
		"status":      {"open"},
	}).AssertRedirect("/admin/tasks")

	client.AssertDatabaseHas("tasks", db.Values{"title": "Ship webhooks", "status": "open"})
}

func TestEditorCanViewTasks(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")
	client.ActingAs(&editor).Get("/admin/tasks").AssertOK().AssertInertia("admin/tasks/Index")
}

func TestTasksIndexFiltersByPrefix(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	first := tasks.Task{UserID: &admin.ID, Title: "Alpha task", Status: "open"}
	second := tasks.Task{UserID: &admin.ID, Title: "Zulu task", Status: "open"}
	if err := model.Create(client.Context(), &first); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &second); err != nil {
		t.Fatal(err)
	}

	as.Get("/admin/tasks?q=Alpha&status=open").AssertOK().AssertInertia("admin/tasks/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "Alpha")
			props.Equals("status", "open")
			props.Count("tasks.data", 1).First("tasks.data", func(row *webtest.JSON) {
				row.Equals("title", "Alpha task").Etc()
			})
		})
}

func TestAdminCanBulkUpdateAndDeleteTasks(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	a := tasks.Task{UserID: &admin.ID, Title: "Bulk A", Status: "open"}
	b := tasks.Task{UserID: &admin.ID, Title: "Bulk B", Status: "open"}
	if err := model.Create(client.Context(), &a); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &b); err != nil {
		t.Fatal(err)
	}

	as.PostJSON("/admin/tasks/bulk-status", map[string]any{
		"ids": []int64{a.ID, b.ID}, "status": "done",
	}).AssertRedirect("/admin/tasks")
	client.AssertDatabaseHas("tasks", db.Values{"id": a.ID, "status": "done"})
	client.AssertDatabaseHas("tasks", db.Values{"id": b.ID, "status": "done"})

	as.PostJSON("/admin/tasks/bulk-destroy", map[string]any{
		"ids": []int64{a.ID, b.ID},
	}).AssertRedirect("/admin/tasks")
	client.AssertDatabaseMissing("tasks", db.Values{"id": a.ID})
	client.AssertDatabaseMissing("tasks", db.Values{"id": b.ID})
}

func TestEditorBulkActionsOnlyOwnTasks(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")
	admin, err := model.Query[models.User]().Where("email", "=", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	own := tasks.Task{UserID: &editor.ID, Title: "Mine", Status: "open"}
	theirs := tasks.Task{UserID: &admin.ID, Title: "Theirs", Status: "open"}
	if err := model.Create(client.Context(), &own); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &theirs); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&editor).PostJSON("/admin/tasks/bulk-status", map[string]any{
		"ids": []int64{own.ID, theirs.ID}, "status": "doing",
	}).AssertRedirect("/admin/tasks")

	client.AssertDatabaseHas("tasks", db.Values{"id": own.ID, "status": "doing"})
	client.AssertDatabaseHas("tasks", db.Values{"id": theirs.ID, "status": "open"})
}

func TestTasksIndexFiltersByStatus(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	open := tasks.Task{UserID: &admin.ID, Title: "Open one", Status: "open"}
	done := tasks.Task{UserID: &admin.ID, Title: "Done one", Status: "done"}
	if err := model.Create(client.Context(), &open); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &done); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/admin/tasks?status=done").AssertOK().AssertInertia("admin/tasks/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("status", "done")
			props.Has("tasks.data")
		})
}

func TestAPITasksCRUD(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Post("/admin/tasks", url.Values{
		"title": {"Bad date"}, "status": {"open"}, "due_at": {"next tuesday"},
	}).AssertInvalid("due_at")
}

func TestBulkTaskActionsPublishAnEventPerTask(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	a := tasks.Task{UserID: &admin.ID, Title: "Bulk A", Status: "open"}
	b := tasks.Task{UserID: &admin.ID, Title: "Bulk B", Status: "open"}
	for _, task := range []*tasks.Task{&a, &b} {
		if err := model.Create(client.Context(), task); err != nil {
			t.Fatal(err)
		}
	}
	dispatched := eventtest.New(client, eventtest.Only(tasks.Updated{}, tasks.Deleted{}))
	as := client.ActingAs(&admin)

	as.PostJSON("/admin/tasks/bulk-status", map[string]any{"ids": []int64{a.ID, b.ID}, "status": "done"}).AssertRedirect("/admin/tasks")
	as.PostJSON("/admin/tasks/bulk-destroy", map[string]any{"ids": []int64{a.ID, b.ID}}).AssertRedirect("/admin/tasks")

	dispatched.AssertDispatchedTimes[tasks.Updated](2)
	dispatched.AssertDispatched(func(e tasks.Updated) bool { return e.Task.ID == a.ID && e.Task.Status == "done" })
	dispatched.AssertDispatchedTimes[tasks.Deleted](2)
}

func TestTaskWebhookPayloadsKeepTheirShape(t *testing.T) {
	t.Parallel()
	task := tasks.Task{ID: 3, Title: "Ship", Status: "done"}

	if got := (tasks.Updated{Task: task}).WebhookPayload(); !reflect.DeepEqual(got, map[string]any{"id": int64(3), "title": "Ship", "status": "done"}) {
		t.Fatalf("task.updated payload = %v", got)
	}
	if got := (tasks.Deleted{Task: task}).WebhookPayload(); !reflect.DeepEqual(got, map[string]any{"id": int64(3), "title": "Ship"}) {
		t.Fatalf("task.deleted payload = %v", got)
	}
}
