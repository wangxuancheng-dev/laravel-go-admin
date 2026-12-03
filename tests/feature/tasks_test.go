package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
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
