package sms_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/tests"
)

func verifiedMembers(t *testing.T, client *laraveltest.Client, phone string) int {
	t.Helper()
	n, err := db.Table("members").Where("phone", "=", phone).WhereNotNull("phone_verified_at").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAMemberSignsUpAndBackInWithATextedCode(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", map[string]any{"login": false})
	api := gateway(client)
	guest := client.NewBrowser()

	guest.Get("/members/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("phone_login", true).Etc()
	})
	guest.From("/members/login").Post("/members/phone/code", url.Values{"phone": {"138 0013 8000"}}).AssertRedirectBack()
	api.AssertSentCount(1)
	guest.Post("/members/phone/login", url.Values{"phone": {number}, "code": {"000000x"}}).AssertInvalid("code")
	guest.Post("/members/phone/login", url.Values{"phone": {number}, "code": {lastCode(t, api)}}).
		AssertRedirect("/members/account")
	guest.Get("/members/account").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("member.name", "****8000").Equals("member.phone_verified", true).Equals("member.has_password", false).Etc()
	})

	guest.Post("/members/logout", nil).AssertRedirect("/members/login")
	client.Travel(2 * time.Minute)
	guest.From("/members/login").Post("/members/phone/code", url.Values{"phone": {number}}).AssertRedirectBack()
	guest.Post("/members/phone/login", url.Values{"phone": {number}, "code": {lastCode(t, api)}}).
		AssertRedirect("/members/account")
	if n := verifiedMembers(t, client, e164Number); n != 1 {
		t.Fatalf("members with the number = %d, want the one account", n)
	}
}

func TestAMemberPutsANumberOnTheirAccountThatNoOtherMemberHolds(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	api := gateway(client)
	as := client.ActingAs(&admin)
	signIn := func(name, email string) *laraveltest.Client {
		as.Post("/admin/members", url.Values{"name": {name}, "email": {email}, "status": {"active"}, "password": {"Password123"}}).
			AssertRedirect("/admin/members")
		browser := client.NewBrowser()
		browser.Post("/members/login", url.Values{"email": {email}, "password": {"Password123"}}).AssertRedirect("/members/account")
		return browser
	}
	ava := signIn("Ava", "ava@members.test")

	ava.From("/members/account").Post("/members/account/phone/code", url.Values{"phone": {number}}).AssertRedirectBack()
	ava.Put("/members/account/phone", url.Values{"phone": {number}, "code": {"wrong"}}).AssertInvalid("code")
	ava.Put("/members/account/phone", url.Values{"phone": {number}, "code": {lastCode(t, api)}}).
		AssertRedirect("/members/account")
	client.AssertDatabaseHas("members", db.Values{"email": "ava@members.test", "phone": e164Number})
	if n := verifiedMembers(t, client, e164Number); n != 1 {
		t.Fatalf("verified members with the number = %d", n)
	}

	bo := signIn("Bo", "bo@members.test")
	bo.From("/members/account").Post("/members/account/phone/code", url.Values{"phone": {number}}).AssertInvalid("phone")
	api.AssertSentCount(1)
}

func TestMemberPhoneSignInNeedsAGateway(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	guest := client.NewBrowser()

	guest.Get("/members/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("phone_login", false).Etc()
	})
	guest.Post("/members/phone/code", url.Values{"phone": {number}}).AssertNotFound()
}

func TestAnAppSignsAMemberInWithATextedCode(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	saveGateway(t, client.ActingAs(&admin), "/admin", nil)
	api := gateway(client)

	client.PostJSON("/api/public/v1/members/phone/code", map[string]any{"phone": number}).AssertNoContent()
	issued := client.PostJSON("/api/public/v1/members/phone/tokens", map[string]any{
		"phone": number, "code": lastCode(t, api), "device_name": "H5",
	}).AssertCreated().JSON[struct {
		Token string `json:"token"`
	}]()
	client.NewBrowser().WithToken(issued.Token).GetJSON("/api/public/v1/members/me").AssertOK().
		AssertJSONMatches(func(body *webtest.JSON) {
			body.Equals("phone", e164Number).Equals("phone_verified", true).Etc()
		})
}
