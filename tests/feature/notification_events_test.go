package feature_test

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/internal/i18n"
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
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	manager := tests.UserWith(t, client, "manager@example.com", "users.view", "users.manage")
	viewer := tests.UserWith(t, client, "viewer@example.com", "users.view")

	client.ActingAs(&admin).Post("/admin/users", url.Values{
		"name": {"Jane"}, "email": {"jane@example.com"}, "password": {"Password123"},
	}).AssertRedirect("/admin/users")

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

// An endpoint that keeps failing is reported once an hour, not per event.
func TestAWebhookThatGivesUpIsReportedToItsManagers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	endpoint, _, err := actions.CreateWebhook(client.Context(), "https://example.com/hooks", "*")
	if err != nil {
		t.Fatal(err)
	}

	job := jobs.DeliverWebhook{EndpointID: endpoint.ID, Event: "task.created", Payload: map[string]any{"id": 1}, Attempt: 1}
	if err := job.Failed(client.Context(), errors.New("unexpected status 500")); err != nil {
		t.Fatal(err)
	}

	if err := job.Failed(client.Context(), errors.New("unexpected status 502")); err != nil {
		t.Fatal(err)
	}

	notes := noticesFor(t, client, admin.ID, models.NotifyWebhookFailed)
	want := "The task.created webhook to https://example.com/hooks failed: unexpected status 500"
	if len(notes) != 1 || notes[0].Body.String() != want {
		t.Fatalf("admin got %+v, want %q", notes, want)
	}
}

func TestAccountOwnersHearOfSecurityChanges(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(demo.ID, 10)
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

func TestOldNotificationsArePruned(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	if _, err := db.Table("notifications").Where("user_id", "=", admin.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx).UTC()
	days := func(n int) time.Time { return now.AddDate(0, 0, -n) }
	for title, at := range map[string][2]any{
		"read long ago":   {days(100), days(91)},
		"read recently":   {days(100), days(10)},
		"unread, old":     {days(100), nil},
		"unread, ancient": {days(400), nil},
	} {
		if err := db.Table("notifications").Insert(ctx, db.Values{
			"user_id": admin.ID, "type": models.NotifySecurity,
			"title": i18n.Literal(title), "body": i18n.Literal(""),
			"created_at": at[0], "updated_at": at[0], "read_at": at[1],
		}); err != nil {
			t.Fatal(err)
		}
	}

	n, err := actions.PruneNotifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("pruned %d, want 2", n)
	}
	var left []string
	for _, note := range noticesFor(t, client, admin.ID, models.NotifySecurity) {
		left = append(left, note.Title.String())
	}
	slices.Sort(left)
	if !slices.Equal(left, []string{"read recently", "unread, old"}) {
		t.Fatalf("left %v", left)
	}
}
