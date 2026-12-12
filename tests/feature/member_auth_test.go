package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/modules/members"
)

func TestMemberSignsInAndOutOnPublicPages(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/members", url.Values{
		"name": {"Alice"}, "phone": {""}, "email": {"alice@members.test"},
		"note": {""}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/members")
	client.AssertDatabaseHas("members", db.Values{
		"email": "alice@members.test", "status": "active",
	})
	row, err := model.Query[members.Member]().Where("email", "=", "alice@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if row.Password == "" || row.Password == "Password123" {
		t.Fatalf("password should be hashed, got %q", row.Password)
	}

	guest := client.NewBrowser()
	guest.Get("/members/login").AssertOK().AssertInertia("public/members/Login")
	guest.Post("/members/login", url.Values{
		"email": {"alice@members.test"}, "password": {"wrong"},
	}).AssertInvalid("email")

	guest.Post("/members/login", url.Values{
		"email": {"alice@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK().AssertInertia("public/members/Account").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("member.email", "alice@members.test").Equals("member.name", "Alice").Etc()
		})

	guest.Post("/members/logout", url.Values{}).AssertRedirect("/members/login")
	guest.Get("/members/account").AssertRedirect("/members/login")
}

func TestMemberCannotSignInWhenDisabledOrWithoutPassword(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/members", url.Values{
		"name": {"Bob"}, "email": {"bob@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/members")
	row, err := model.Query[members.Member]().Where("email", "=", "bob@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Bob"}, "email": {"bob@members.test"}, "status": {"disabled"}, "password": {""},
	}).AssertRedirect("/members")

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"bob@members.test"}, "password": {"Password123"},
	}).AssertInvalid("email")

	as.Post("/members", url.Values{
		"name": {"Carol"}, "email": {"carol@members.test"}, "status": {"active"},
	}).AssertRedirect("/members")
	guest.Post("/members/login", url.Values{
		"email": {"carol@members.test"}, "password": {"Password123"},
	}).AssertInvalid("email")
}

func TestMemberUpdatesAccountNameAndPassword(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/members", url.Values{
		"name": {"Dana"}, "email": {"dana@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/members")

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"dana@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")

	guest.Put("/members/account", url.Values{
		"name": {"Dana Lee"},
	}).AssertRedirect("/members/account")
	client.AssertDatabaseHas("members", db.Values{"email": "dana@members.test", "name": "Dana Lee"})

	guest.Put("/members/account", url.Values{
		"name": {"Dana Lee"}, "current_password": {"wrong"},
		"password": {"Password456"}, "password_confirmation": {"Password456"},
	}).AssertInvalid("current_password")

	guest.Put("/members/account", url.Values{
		"name": {"Dana Lee"}, "current_password": {"Password123"},
		"password": {"Password456"}, "password_confirmation": {"Password456"},
	}).AssertRedirect("/members/account")
	// This device stays signed in with the new fingerprint.
	guest.Get("/members/account").AssertOK()

	other := client.NewBrowser()
	other.Post("/members/login", url.Values{
		"email": {"dana@members.test"}, "password": {"Password123"},
	}).AssertInvalid("email")
	other.Post("/members/login", url.Values{
		"email": {"dana@members.test"}, "password": {"Password456"},
	}).AssertRedirect("/members/account")
}

func TestAdminRequiresEmailWhenSettingMemberPassword(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/members", url.Values{
		"name": {"Eve"}, "status": {"active"}, "password": {"Password123"},
	}).AssertInvalid("email")
}

func TestAdminPasswordChangeEndsOtherMemberSessions(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/members", url.Values{
		"name": {"Helen"}, "email": {"helen@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/members")
	row, err := model.Query[members.Member]().Where("email", "=", "helen@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"helen@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK()

	as.Put("/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Helen"}, "email": {"helen@members.test"}, "status": {"active"},
		"password": {"Password456"},
	}).AssertRedirect("/members")
	guest.Get("/members/account").AssertRedirect("/members/login")

	guest.Post("/members/login", url.Values{
		"email": {"helen@members.test"}, "password": {"Password456"},
	}).AssertRedirect("/members/account")
}

func TestClearingMemberEmailEndsVisitorSession(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/members", url.Values{
		"name": {"Gus"}, "email": {"gus@members.test"}, "status": {"active"},
		"password": {"Password123"},
	}).AssertRedirect("/members")
	row, err := model.Query[members.Member]().Where("email", "=", "gus@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	guest := client.NewBrowser()
	guest.Post("/members/login", url.Values{
		"email": {"gus@members.test"}, "password": {"Password123"},
	}).AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK()

	as.Put("/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Gus"}, "email": {""}, "status": {"active"}, "password": {""},
	}).AssertRedirect("/members")
	guest.Get("/members/account").AssertRedirect("/members/login")
}

func TestMemberAPIUpdateKeepsOwnEmail(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	api := apiToken(t, client, "admin@example.com", "Admin123")

	created := api.PostJSON("/api/v1/members", map[string]any{
		"name": "Fran", "email": "fran@members.test", "status": "active",
		"password": "Password123",
	}).AssertCreated().JSON[struct {
		ID int64 `json:"id"`
	}]()

	api.PutJSON("/api/v1/members/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"name": "Fran Lee", "email": "fran@members.test", "status": "active",
	}).AssertOK().AssertJSON(map[string]any{
		"name": "Fran Lee", "email": "fran@members.test",
	})
}
