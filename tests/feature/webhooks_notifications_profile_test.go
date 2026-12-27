package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/internal/i18n"
	"app/internal/safeurl"
	"app/jobs"
	"app/models"
	"app/notifications"
)

func TestWebhookEndpointsCRUD(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/webhooks", url.Values{
		"url":    {"https://example.com/hooks"},
		"events": {"article.created"},
	}).AssertRedirect("/admin/webhooks")

	client.AssertDatabaseHas("webhook_endpoints", db.Values{
		"url": "https://example.com/hooks", "events": "article.created",
	})

	endpoint, err := model.Query[models.WebhookEndpoint]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	oldSecret := endpoint.Secret.Value
	stored, err := db.Table("webhook_endpoints").Value[string](client.Context(), "secret")
	if err != nil || strings.Contains(stored, "whsec_") {
		t.Fatalf("the secret is stored as %q, %v", stored, err)
	}
	client.ActingAs(&admin).Post("/admin/webhooks/"+strconv.FormatInt(endpoint.ID, 10)+"/rotate-secret", url.Values{}).
		AssertRedirect("/admin/webhooks")
	fresh, err := model.Query[models.WebhookEndpoint]().Find(client.Context(), endpoint.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(fresh.Secret.Value, "whsec_") || fresh.Secret.Value == oldSecret {
		t.Fatal("expected rotated webhook secret")
	}
	client.ActingAs(&admin).Delete("/admin/webhooks/" + strconv.FormatInt(endpoint.ID, 10)).
		AssertRedirect("/admin/webhooks")
}

func TestWebhookRejectsPrivateURLs(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Post("/admin/webhooks", url.Values{
		"url":    {"http://127.0.0.1/hooks"},
		"events": {"*"},
	}).AssertInvalid("url")
}

func TestProductionWebhooksRequireHTTPS(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "false", "APP_URL": "https://example.com",
		"CACHE_STORE": "database", "SESSION_DRIVER": "database", "METRICS_TOKEN": "test-metrics",
	}))
	client.ActingAs(&admin).Post("/admin/webhooks", url.Values{
		"url":    {"http://example.com/hooks"},
		"events": {"*"},
	}).AssertInvalid("url")
	client.ActingAs(&admin).Post("/admin/webhooks", url.Values{
		"url":    {"https://example.com/hooks"},
		"events": {"*"},
	}).AssertRedirect("/admin/webhooks")
}

func TestCreatingArticleDispatchesWebhookJob(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	queue := queuetest.New(client)

	_, _, err := actions.CreateWebhook(client.Context(), "https://example.com/hooks", "article.created")
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Post("/admin/articles", url.Values{
		"title": {"Hooked"}, "body": {"x"}, "published": {"true"},
	}).AssertRedirect("/admin/articles")

	queue.AssertPushed[jobs.DeliverWebhook]()
}

func TestWebhookDeliveryIsRecorded(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	t.Cleanup(safeurl.AllowForTest(srv.URL))

	endpoint, _, err := actions.CreateWebhook(client.Context(), srv.URL, "*")
	if err != nil {
		t.Fatal(err)
	}
	queuetest.Attempt(t, client.Context(), jobs.DeliverWebhook{
		EndpointID: endpoint.ID,
		Event:      "task.created",
		Payload:    map[string]any{"id": 1},
		Attempt:    1,
	}).AssertSucceeded()
	client.AssertDatabaseHas("webhook_deliveries", db.Values{
		"webhook_endpoint_id": endpoint.ID,
		"event":               "task.created",
		"status":              "success",
	})
}

func TestWebhookDeliveriesFilterByStatus(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	endpoint, _, err := actions.CreateWebhook(client.Context(), "https://example.com/hooks", "*")
	if err != nil {
		t.Fatal(err)
	}
	ok := models.WebhookDelivery{
		WebhookEndpointID: endpoint.ID, Event: "task.created", Payload: "{}", Status: "success", Attempt: 1,
	}
	fail := models.WebhookDelivery{
		WebhookEndpointID: endpoint.ID, Event: "task.updated", Payload: "{}", Status: "failed", Attempt: 1,
	}
	if err := model.Create(client.Context(), &ok); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &fail); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/admin/webhooks?status=failed").AssertOK().AssertInertia("admin/webhooks/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("status", "failed")
			props.Has("deliveries.data")
			props.Count("deliveries.data", 1)
			props.Missing("deliveries.total")
		})
}

func TestWebhookFormOffersEveryPublishedEvent(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/admin/webhooks").AssertOK().AssertInertia("admin/webhooks/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Contains("events", "user.created")
			props.Contains("events", "article.created")
			props.Contains("events", "task.deleted")
		})
}

func TestProfileUpdateAndNotifications(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/admin/profile").AssertOK().AssertInertia("admin/profile/Edit")
	client.ActingAs(&admin).Post("/admin/profile", url.Values{
		"name":  {"Admin Updated"},
		"email": {"admin@example.com"},
	}).AssertRedirect("/admin/profile")
	client.AssertDatabaseHas("users", db.Values{"name": "Admin Updated", "email": "admin@example.com"})

	if err := actions.NotifyUser(client.Context(), admin.ID, notifications.Notice{Type: "test", Title: i18n.Literal("Hello"), Body: i18n.Literal("Body")}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Get("/admin/dashboard").
		AssertOK().
		AssertProp("unread_notifications", 1)
	client.ActingAs(&admin).Get("/admin/notifications").AssertOK().AssertInertia("admin/notifications/Index")
	client.AssertDatabaseHas("notifications", db.Values{"title": i18n.Literal("Hello"), "user_id": admin.ID})
}

func TestServiceAccountClientAuthenticatesWithoutUser(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

func TestChangingEmailOrPasswordNeedsTheCurrentPassword(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/admin/profile", url.Values{
		"name": {"Admin"}, "email": {"taken-over@example.com"},
	}).AssertInvalid("current_password")
	as.Post("/admin/profile", url.Values{
		"name": {"Admin"}, "email": {"admin@example.com"},
		"password": {"NewSecret123"}, "password_confirmation": {"NewSecret123"}, "current_password": {"wrong"},
	}).AssertInvalid("current_password")
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "email": "admin@example.com"})

	as.Post("/admin/profile", url.Values{
		"name": {"Admin"}, "email": {"admin@example.com"},
		"password": {"NewSecret123"}, "password_confirmation": {"NewSecret123"}, "current_password": {"Admin123"},
	}).AssertRedirect("/admin/profile")
}

func TestProfilePasswordChangeKeepsTheCurrentSession(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	browser := client.NewBrowser()
	browser.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}).
		AssertRedirect("/admin/dashboard")
	browser.Post("/admin/profile", url.Values{
		"name": {"Admin"}, "email": {"admin@example.com"},
		"password": {"NewerSecret123"}, "password_confirmation": {"NewerSecret123"}, "current_password": {"Admin123"},
	}).AssertRedirect("/admin/profile")
	browser.Get("/admin/profile").AssertOK().AssertInertia("admin/profile/Edit")
}

func TestSigningOutOtherSessionsClearsRememberToken(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	if _, err := db.Table("users").Where("id", "=", admin.ID).Update(client.Context(), db.Values{"remember_token": "stolen"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := actions.IssueTokenForUser(client.Context(), admin.ID, "phone", 0); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Post("/admin/profile/sessions/logout-others", nil).AssertRedirect("/admin/profile")
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "remember_token": nil})
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"user_id": admin.ID, "name": "phone"})
}

func TestWebhookDeliveryForADeletedEndpointIsDropped(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	queuetest.Attempt(t, client.Context(), jobs.DeliverWebhook{
		EndpointID: 999,
		Event:      "task.created",
		Payload:    map[string]any{"id": 1},
		Attempt:    1,
	}).AssertDeleted()
}

func TestWebhookDeliveryKeepsTheWholePayloadForRetries(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(safeurl.AllowForTest(srv.URL))

	endpoint, _, err := actions.CreateWebhook(client.Context(), srv.URL, "*")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("x", 10000)
	queuetest.Attempt(t, client.Context(), jobs.DeliverWebhook{
		EndpointID: endpoint.ID, Event: "article.created", Payload: map[string]any{"body": body}, Attempt: 1,
	}).AssertSucceeded()

	delivery, err := model.Query[models.WebhookDelivery]().Where("webhook_endpoint_id", "=", endpoint.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(delivery.Payload), &payload); err != nil || payload["body"] != body {
		t.Fatalf("stored payload can't be replayed: err=%v len=%d", err, len(delivery.Payload))
	}
}

func TestBellPanelReadsAndMarksNotificationsAsJSON(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	for _, title := range []string{"First", "Second"} {
		if err := actions.NotifyUser(client.Context(), admin.ID, notifications.Notice{Type: models.NotifySecurity, Title: i18n.Literal(title), Body: i18n.Literal("Body")}); err != nil {
			t.Fatal(err)
		}
	}
	as := client.ActingAs(&admin)

	list := as.GetJSON("/admin/notifications").AssertOK().JSON[struct {
		Data []actions.NotificationItem `json:"data"`
	}]()
	if len(list.Data) != 2 || list.Data[0].Title != "Second" {
		t.Fatalf("panel should list the newest first, got %+v", list.Data)
	}

	as.PostJSON("/admin/notifications/"+strconv.FormatInt(list.Data[0].ID, 10)+"/read", nil).AssertNoContent()
	as.Get("/admin/dashboard").AssertProp("unread_notifications", 1)
	as.PostJSON("/admin/notifications/read-all", nil).AssertNoContent()
	as.Get("/admin/dashboard").AssertProp("unread_notifications", 0)
}

func TestSendTestQueuesATestEventWhateverTheEndpointSubscribesTo(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	queue := queuetest.New(client)
	endpoint, _, err := actions.CreateWebhook(client.Context(), "https://example.com/hooks", "article.created")
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Post("/admin/webhooks/"+strconv.FormatInt(endpoint.ID, 10)+"/test", url.Values{}).
		AssertRedirect("/admin/webhooks")

	queue.AssertPushed(func(job queuetest.Job[jobs.DeliverWebhook]) bool {
		return job.Job.EndpointID == endpoint.ID && job.Job.Event == jobs.WebhookTestEvent
	})
}

func TestSendTestForAMissingEndpointIsNotFound(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	queue := queuetest.New(client)

	client.ActingAs(&admin).Post("/admin/webhooks/999999/test", url.Values{}).AssertNotFound()

	queue.AssertNotPushed[jobs.DeliverWebhook]()
}

func TestOldWebhookDeliveriesArePruned(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	ctx := client.Context()
	endpoint, _, err := actions.CreateWebhook(ctx, "https://example.com/hook", "*")
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx).UTC()
	for event, age := range map[string]int{"old.event": 31, "recent.event": 29} {
		at := now.AddDate(0, 0, -age)
		if err := db.Table("webhook_deliveries").Insert(ctx, db.Values{
			"webhook_endpoint_id": endpoint.ID, "event": event, "payload": "{}",
			"status": "success", "attempt": 1, "created_at": at, "updated_at": at,
		}); err != nil {
			t.Fatal(err)
		}
	}

	n, err := actions.PruneWebhookDeliveries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pruned %d, want 1", n)
	}
	client.AssertDatabaseMissing("webhook_deliveries", db.Values{"event": "old.event"})
	client.AssertDatabaseHas("webhook_deliveries", db.Values{"event": "recent.event"})
}
