package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/jobs"
	"app/models"
)

func TestWebhookEndpointsCRUD(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/webhooks", url.Values{
		"url":    {"https://example.com/hooks"},
		"events": {"article.created"},
	}).AssertRedirect("/webhooks")

	client.AssertDatabaseHas("webhook_endpoints", db.Values{
		"url": "https://example.com/hooks", "events": "article.created",
	})

	endpoint, err := model.Query[models.WebhookEndpoint]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Delete("/webhooks/" + strconv.FormatInt(endpoint.ID, 10)).
		AssertRedirect("/webhooks")
}

func TestCreatingArticleDispatchesWebhookJob(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	queue := queuetest.New(client)

	_, _, err := actions.CreateWebhook(client.Context(), "https://example.com/hooks", "article.created")
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Post("/articles", url.Values{
		"title": {"Hooked"}, "slug": {"hooked"}, "body": {"x"}, "published": {"true"},
	}).AssertRedirect("/articles")

	queue.AssertPushed[jobs.DeliverWebhook]()
}

func TestProfileUpdateAndNotifications(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/profile").AssertOK().AssertInertia("admin/profile/Edit")
	client.ActingAs(&admin).Post("/profile", url.Values{
		"name":  {"Admin Updated"},
		"email": {"admin@example.com"},
	}).AssertRedirect("/profile")
	client.AssertDatabaseHas("users", db.Values{"name": "Admin Updated", "email": "admin@example.com"})

	if err := actions.NotifyUser(client.Context(), admin.ID, "test", "Hello", "Body"); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Get("/notifications").AssertOK().AssertInertia("admin/notifications/Index")
	client.AssertDatabaseHas("notifications", db.Values{"title": "Hello", "user_id": admin.ID})
}

func TestServiceAccountClientAuthenticatesWithoutUser(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	api := client.WithToken(issued.JSON[struct {
		Token string `json:"token"`
	}]().Token)

	created := api.PostJSON("/api/v1/clients", map[string]any{
		"name": "bot", "scopes": "tasks:read,articles:read", "service": true,
	}).AssertCreated()
	key := created.JSON[struct {
		Key     string `json:"key"`
		Service bool   `json:"service"`
	}]()
	if !key.Service || key.Key == "" {
		t.Fatalf("unexpected client %#v", key)
	}

	me := client.WithToken(key.Key).GetJSON("/api/v1/me").AssertOK()
	body := me.JSON[struct {
		Service bool   `json:"service"`
		Name    string `json:"name"`
	}]()
	if !body.Service || body.Name != "bot" {
		t.Fatalf("expected service bot, got %#v", body)
	}
	client.WithToken(key.Key).GetJSON("/api/v1/articles").AssertOK()
	client.WithToken(key.Key).GetJSON("/api/v1/tasks").AssertOK()
	client.WithToken(key.Key).PostJSON("/api/v1/tasks", map[string]any{
		"title": "nope", "status": "open",
	}).AssertForbidden()
}

func TestServiceAccountWriteScopesCannotCreateButCanUpdate(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	api := client.WithToken(issued.JSON[struct {
		Token string `json:"token"`
	}]().Token)

	created := api.PostJSON("/api/v1/clients", map[string]any{
		"name": "writer", "scopes": "tasks:write", "service": true,
	}).AssertCreated()
	key := created.JSON[struct {
		Key string `json:"key"`
	}]().Key
	svc := client.WithToken(key)

	svc.PostJSON("/api/v1/tasks", map[string]any{
		"title": "from bot", "status": "open",
	}).AssertForbidden()

	task := api.PostJSON("/api/v1/tasks", map[string]any{
		"title": "owned", "description": "by admin", "status": "open",
	}).AssertCreated().JSON[struct {
		ID int64 `json:"id"`
	}]()

	svc.PutJSON("/api/v1/tasks/"+strconv.FormatInt(task.ID, 10), map[string]any{
		"title": "owned", "description": "edited by bot", "status": "doing",
	}).AssertOK()
	client.AssertDatabaseHas("tasks", db.Values{"id": task.ID, "status": "doing"})

	_ = admin // keep seeded user referenced for clarity
}
