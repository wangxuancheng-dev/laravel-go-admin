package push_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/internal/i18n"
	"app/models"
	"app/modules/members"
	"app/modules/settings"
	"app/tests"
)

const deviceURL = "/members/device"

func TestAMembersPhoneGetsNotificationsUntilTheySignOut(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/admin/settings/push", url.Values{"jpush_app_key": {"key"}}).AssertInvalid("jpush_secret")
	as.Put("/admin/settings/push", url.Values{"jpush_app_key": {"key"}, "jpush_secret": {"master"}}).AssertRedirect("/admin/settings")
	as.Get("/admin/settings").AssertOK().AssertDontSee("master\"")
	if sealed, err := settings.Get(client.Context(), "push_jpush_master_secret", ""); err != nil || sealed == "" || sealed == "master" {
		t.Fatalf("secret stored as %q (err %v)", sealed, err)
	}

	var ids []int64
	for _, email := range []string{"mia@members.test", "noa@members.test"} {
		as.Post("/admin/members", url.Values{"name": {"M"}, "email": {email}, "status": {"active"}, "password": {"Password123"}})
		row, err := model.Query[members.Member]().Where("email", "=", email).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, row.ID)
	}
	phone := client.NewBrowser()
	phone.PutJSON(deviceURL, map[string]any{"provider": "jpush", "token": "reg-1"}).AssertRedirect("/members/login")
	signIn := func(email string) {
		phone.Post("/members/login", url.Values{"email": {email}, "password": {"Password123"}}).AssertRedirect("/members/account")
		phone.PutJSON(deviceURL, map[string]any{"provider": "smoke", "token": "reg-1"}).AssertInvalid("provider")
		phone.PutJSON(deviceURL, map[string]any{"provider": "jpush", "token": "reg-1"}).AssertNoContent()
	}
	fake := httpclienttest.New(client).Respond("api.jpush.cn/*", httpclienttest.NewSequence(
		httpclienttest.Status(200), httpclienttest.Text(`{"error":{"code":1011}}`).WithStatus(400)))
	send := func(id int64) {
		t.Helper()
		if err := members.Push(client.Context(), id, i18n.Literal("Hi"), i18n.Literal("There"), "/members/orders"); err != nil {
			t.Fatal(err)
		}
	}

	signIn("mia@members.test")
	send(ids[0])
	if sent := fake.Sent(); len(sent) != 1 || !strings.Contains(string(sent[0].Body), `"reg-1"`) || !strings.Contains(string(sent[0].Body), `"path":"/members/orders"`) {
		t.Fatalf("sent %d", len(sent))
	}
	phone.Post("/members/logout", nil)
	signIn("noa@members.test")
	send(ids[0])
	if len(fake.Sent()) != 1 {
		t.Fatal("the last member's notification reached a phone they signed out of")
	}

	// JPush answers that the phone is gone, so it is asked only once.
	send(ids[1])
	send(ids[1])
	if n := len(fake.Sent()); n != 2 {
		t.Fatalf("sent %d, want 2", n)
	}
	client.AssertDatabaseMissing("member_tokens", db.Values{"push_token": "reg-1"})
}

func TestPushKeysAreCheckedAndNeverLogged(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	client.ActingAs(&admin).Put("/admin/settings/push", url.Values{
		"apns_bundle_id": {"com.acme"}, "apns_private_key": {"leaked-apns"},
		"fcm_project_id": {"acme"}, "fcm_private_key": {"leaked-fcm"},
		"jpush_app_key": {"key"}, "jpush_secret": {"leaked-jpush"},
	}).AssertInvalid("apns_private_key", "fcm_private_key", "apns_team_id")
	logs, err := model.Query[models.OperationLog]().Get(client.Context())
	if err != nil || len(logs) == 0 {
		t.Fatalf("logs = %d, err = %v", len(logs), err)
	}
	for _, log := range logs {
		if log.Changes != nil && strings.Contains(*log.Changes, "leaked-") {
			t.Errorf("the operation log keeps a key: %s", *log.Changes)
		}
	}
}
