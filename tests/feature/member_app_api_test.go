package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/modules/members"
)

type appToken struct {
	Token  string `json:"token"`
	Member struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"member"`
}

const appAPI = "/api/public/v1/members"

func TestAnAppSignsAMemberInAndUsesTheirAccountWithAToken(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	client.ActingAs(&admin).Post("/admin/members", url.Values{
		"name": {"Rae"}, "email": {"rae@members.test"}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")

	client.PostJSON(appAPI+"/tokens", map[string]any{"email": "rae@members.test", "password": "wrong"}).AssertInvalid("email")
	client.GetJSON(appAPI + "/me").AssertUnauthorized()

	issued := client.PostJSON(appAPI+"/tokens", map[string]any{
		"email": "rae@members.test", "password": "Password123", "device_name": "iPhone",
	}).AssertCreated().JSON[appToken]()
	if issued.Token == "" || issued.Member.Name != "Rae" {
		t.Fatalf("issued = %+v", issued)
	}
	app := client.NewBrowser().WithToken(issued.Token)

	app.GetJSON(appAPI + "/me").AssertOK().AssertJSONMatches(func(body *webtest.JSON) {
		body.Equals("name", "Rae").Equals("email_verified", true).Etc()
	})
	app.PutJSON(appAPI+"/me", map[string]any{"name": "Rae Lin"}).AssertOK()

	placed := app.PostJSON(appAPI+"/me/orders", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 25,
	}).AssertCreated().JSON[placedOrder]()
	app.GetJSON(appAPI + "/me/orders").AssertOK().AssertJSONMatches(func(body *webtest.JSON) {
		body.Count("data", 1).Equals("data.0.number", placed.Order.Number).Equals("next_before", nil).Etc()
	})
	app.GetJSON(appAPI + "/me/orders/" + placed.Order.Number).AssertOK()
	app.GetJSON(appAPI + "/me/orders/nope").AssertNotFound()

	app.DeleteJSON(appAPI + "/tokens/current").AssertNoContent()
	app.GetJSON(appAPI + "/me").AssertUnauthorized()
}

func TestAnAppRegisteredMemberMustVerifyBeforeOrdering(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON(appAPI+"/register", map[string]any{
		"name": "Sol", "email": "sol@members.test", "password": "Password123",
	}).AssertCreated().JSON[appToken]()
	app := client.NewBrowser().WithToken(issued.Token)

	app.GetJSON(appAPI + "/me").AssertOK().AssertJSONMatches(func(body *webtest.JSON) {
		body.Equals("email_verified", false).Etc()
	})
	app.GetJSON(appAPI + "/me/orders").AssertForbidden()
}

func TestChangingAMembersPasswordOrDisablingThemEndsTheirAppTokens(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/admin/members", url.Values{
		"name": {"Tao"}, "email": {"tao@members.test"}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")
	row, err := model.Query[members.Member]().Where("email", "=", "tao@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	signIn := func() *laraveltest.Client {
		issued := client.PostJSON(appAPI+"/tokens", map[string]any{"email": "tao@members.test", "password": "Password123"}).
			AssertCreated().JSON[appToken]()
		return client.NewBrowser().WithToken(issued.Token)
	}
	member := "/admin/members/" + strconv.FormatInt(row.ID, 10)

	app := signIn()
	as.Put(member, url.Values{"name": {"Tao"}, "email": {"tao@members.test"}, "status": {"disabled"}, "password": {""}}).AssertRedirect("/admin/members")
	app.GetJSON(appAPI + "/me").AssertUnauthorized()

	as.Put(member, url.Values{"name": {"Tao"}, "email": {"tao@members.test"}, "status": {"active"}, "password": {""}}).AssertRedirect("/admin/members")
	app = signIn()
	as.Put(member, url.Values{"name": {"Tao"}, "email": {"tao@members.test"}, "status": {"active"}, "password": {"Password456"}}).AssertRedirect("/admin/members")
	app.GetJSON(appAPI + "/me").AssertUnauthorized()
}
