package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/modules/members"
	"app/modules/orders"
	"app/modules/support"
)

func addMember(t *testing.T, client *laraveltest.Client, admin *models.User, email string) members.Member {
	t.Helper()
	client.ActingAs(admin).Post("/admin/members", url.Values{
		"name": {"Mia"}, "email": {email}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")
	row, err := model.Query[members.Member]().Where("email", "=", email).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func signInMember(client *laraveltest.Client, email string) *laraveltest.Client {
	browser := client.NewBrowser()
	browser.Post("/members/login", url.Values{"email": {email}, "password": {"Password123"}}).AssertRedirect("/members/account")
	return browser
}

// lapse ends every session, as SESSION_LIFETIME does to one left alone.
func lapse(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	client.Travel(3 * time.Hour)
}

func TestAMemberStaysSignedInAfterTheSessionLapses(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	row := addMember(t, client, &admin, "mia@members.test")
	phone, laptop := signInMember(client, "mia@members.test"), signInMember(client, "mia@members.test")

	lapse(t, client)
	phone.Get("/members/account").AssertOK()
	laptop.Get("/members/account").AssertOK()

	// Signing out ends that browser for good, and no other.
	laptop.Post("/members/logout", nil).AssertRedirect("/members/login")
	laptop.Get("/members/account").AssertRedirect("/members/login")
	lapse(t, client)
	phone.Get("/members/account").AssertOK()

	client.NewBrowser().ActingAs(&admin).Put("/admin/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Mia"}, "email": {"mia@members.test"}, "status": {"active"}, "password": {"Password456"},
	}).AssertRedirect("/admin/members")
	phone.Get("/members/account").AssertRedirect("/members/login")
	client.AssertDatabaseMissing("member_tokens", db.Values{"member_id": row.ID})
}

func TestAMemberDeletesTheirAccountAndItsChatsButNotItsOrders(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	row, other := addMember(t, client, &admin, "mia@members.test"), addMember(t, client, &admin, "noa@members.test")
	ctx := client.Context()
	order := orders.Order{Number: "kept", MemberID: &row.ID, Amount: 100, Currency: "usd", Status: orders.StatusPaid, Product: "{}", Metadata: "{}"}
	if err := model.Create(ctx, &order); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{row.ID, other.ID} {
		chat := support.Conversation{VisitorName: "Mia", VisitorLanguage: "en", RequesterID: &id, Status: support.StatusOpen}
		if err := model.Create(ctx, &chat); err != nil {
			t.Fatal(err)
		}
	}

	mia := signInMember(client, "mia@members.test")
	mia.DeleteJSON("/members/account", map[string]any{"current_password": "wrong"}).AssertInvalid("current_password")
	client.AssertDatabaseHas("members", db.Values{"id": row.ID})
	mia.DeleteJSON("/members/account", map[string]any{"current_password": "Password123"}).AssertRedirect("/members/login")
	mia.Get("/members/account").AssertRedirect("/members/login")

	client.AssertDatabaseMissing("members", db.Values{"id": row.ID})
	client.AssertDatabaseMissing("member_tokens", db.Values{"member_id": row.ID})
	client.AssertDatabaseMissing("support_conversations", db.Values{"requester_id": row.ID})
	client.AssertDatabaseHas("support_conversations", db.Values{"requester_id": other.ID})
	client.AssertDatabaseHas("orders", db.Values{"number": "kept"})
}

func TestAnAppDeletesTheAccountWithTheMembersPassword(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	addMember(t, client, &admin, "mia@members.test")
	issued := client.PostJSON(appAPI+"/tokens", map[string]any{"email": "mia@members.test", "password": "Password123"}).
		AssertCreated().JSON[appToken]()
	app := client.NewBrowser().WithToken(issued.Token)
	app.DeleteJSON(appAPI+"/me", map[string]any{}).AssertInvalid("current_password")
	app.DeleteJSON(appAPI+"/me", map[string]any{"current_password": "Password123"}).AssertNoContent()
	app.GetJSON(appAPI + "/me").AssertUnauthorized()
}

func TestThePrivacyPolicyIsAWebAddressAndStoresGetALargeIcon(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	form := url.Values{"site_name": {"Acme"}, "default_timezone": {"UTC"}, "default_locale": {"en"}, "privacy_url": {"javascript:alert(1)"}}
	as.Put("/admin/settings", form).AssertInvalid("privacy_url")
	form.Set("privacy_url", "https://acme.test/articles/7")
	as.Put("/admin/settings", form).AssertRedirect("/admin/settings")
	client.NewBrowser().Get("/members/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("privacy_url", "https://acme.test/articles/7").Etc()
	})
	// Without a logo there is nothing to build an app's icon from.
	client.Get("/app-icon/1024.png").AssertStatus(http.StatusNotFound)
}

func TestVisitorsAreOfferedTheAppOnlyFromStoresThatHaveIt(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/admin/settings/member-app", url.Values{"ios_url": {"javascript:alert(1)"}, "china_url": {"http://acme.test/app.apk"}, "ios_build": {"-1"}}).
		AssertInvalid("ios_url", "china_url", "ios_build")
	as.Put("/admin/settings/member-app", url.Values{
		"ios_url": {"https://apps.apple.com/app/id1"}, "ios_build": {"7"}, "google_build": {"9"},
	}).AssertRedirect("/admin/settings")
	as.Get("/admin/settings").AssertOK().AssertSee("https://apps.apple.com/app/id1")
	client.NewBrowser().Get("/members/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("app_stores.ios.url", "https://apps.apple.com/app/id1").Equals("app_stores.ios.build", 7).
			Missing("app_stores.google").Missing("app_stores.china").Etc()
	})
}
