package feature_test

import (
	"errors"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/tests"
)

func noticesFor(t *testing.T, client *laraveltest.Client, userID int64, typ string) []models.Notification {
	t.Helper()
	notes, err := model.Query[models.Notification]().Where("user_id", "=", userID).Where("type", "=", typ).OrderBy("id").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return notes
}

func TestANewUserIsAnnouncedToTheOtherUserManagers(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "users.view", "users.manage")
	viewer := tests.UserWith(t, client, "viewer@example.com", "users.view")

	client.ActingAs(&admin).Post("/users", url.Values{
		"name": {"Jane"}, "email": {"jane@example.com"}, "password": {"Password123"},
	}).AssertRedirect("/users")

	notes := noticesFor(t, client, manager.ID, models.NotifyUserCreated)
	if len(notes) != 1 || notes[0].Body.String() != "Jane (jane@example.com) was added to the console." {
		t.Fatalf("manager got %+v", notes)
	}
	if notes[0].Href == nil || *notes[0].Href != "/users?q=jane%40example.com" {
		t.Fatalf("href = %v", notes[0].Href)
	}
	if n := noticesFor(t, client, admin.ID, models.NotifyUserCreated); len(n) != 0 {
		t.Fatalf("the admin who added the user was told about it: %+v", n)
	}
	if n := noticesFor(t, client, viewer.ID, models.NotifyUserCreated); len(n) != 0 {
		t.Fatalf("a user who can't manage users was told: %+v", n)
	}
}

func TestAWebhookThatGivesUpIsReportedToItsManagers(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	endpoint, _, err := actions.CreateWebhook(client.Context(), "https://example.com/hooks", "*")
	if err != nil {
		t.Fatal(err)
	}

	job := jobs.DeliverWebhook{EndpointID: endpoint.ID, Event: "task.created", Payload: map[string]any{"id": 1}, Attempt: 1}
	if err := job.Failed(client.Context(), errors.New("unexpected status 500")); err != nil {
		t.Fatal(err)
	}

	notes := noticesFor(t, client, admin.ID, models.NotifyWebhookFailed)
	want := "The task.created webhook to https://example.com/hooks failed: unexpected status 500"
	if len(notes) != 1 || notes[0].Body.String() != want {
		t.Fatalf("admin got %+v, want %q", notes, want)
	}
}

func TestAccountOwnersHearOfSecurityChanges(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/users/" + strconv.FormatInt(demo.ID, 10)
	as := client.ActingAs(&admin)

	as.From(path+"/edit").Post(path+"/disable", url.Values{}).AssertRedirect(path + "/edit")
	as.From(path + "/edit").Delete(path + "/disable").AssertRedirect(path + "/edit")

	notes := noticesFor(t, client, demo.ID, models.NotifySecurity)
	if len(notes) != 2 ||
		notes[0].Body.String() != "An administrator disabled your account." ||
		notes[1].Body.String() != "An administrator enabled your account again." {
		t.Fatalf("owner got %+v", notes)
	}
	if n := noticesFor(t, client, admin.ID, models.NotifySecurity); len(n) != 0 {
		t.Fatalf("the admin was told about someone else's account: %+v", n)
	}
}
