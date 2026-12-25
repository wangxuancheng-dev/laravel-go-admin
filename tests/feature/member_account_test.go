package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/mails"
	"app/models"
	"app/modules/members"
)

// signedInMember creates an active member through the console and signs
// them in on a fresh browser.
func signedInMember(t *testing.T, client *laraveltest.Client, admin *models.User, name, email string) *laraveltest.Client {
	t.Helper()
	client.ActingAs(admin).Post("/admin/members", url.Values{
		"name": {name}, "email": {email}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")
	browser := client.NewBrowser()
	browser.Post("/members/login", url.Values{"email": {email}, "password": {"Password123"}}).
		AssertRedirect("/members/account")
	return browser
}

func TestMemberSeesOnlyTheirOwnOrderDetails(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	kim := signedInMember(t, client, &admin, "Kim", "kim@members.test")
	lee := signedInMember(t, client, &admin, "Lee", "lee@members.test")

	placed := kim.PostJSON("/members/orders", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 25,
	}).AssertOK().JSON[placedOrder]()
	number := placed.Order.Number

	kim.Get("/members/orders").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("orders", 1).Equals("orders.0.number", number).Equals("older", nil).Etc()
	})
	kim.Get("/members/orders/" + number).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("order.number", number).Equals("order.status", "pending").Equals("order.provider", "fakepay").Etc()
	})
	lee.Get("/members/orders/" + number).AssertNotFound()
	lee.Get("/members/orders").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("orders", 0).Etc()
	})
}

func TestMemberChangesEmailThroughALinkSentToTheNewAddress(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	mia := signedInMember(t, client, &admin, "Mia", "mia@members.test")

	mia.Put("/members/account/email", url.Values{"email": {"mia.new@members.test"}, "current_password": {"wrong"}}).
		AssertInvalid("current_password")
	mia.Put("/members/account/email", url.Values{"email": {"mia.new@members.test"}, "current_password": {"Password123"}}).
		AssertRedirect("/members/account")

	sent := emails.Queued[mails.VerificationEmail]()
	if len(sent) != 1 {
		t.Fatalf("expected 1 confirmation email, got %d", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(link.Path, "/members/email/") {
		t.Fatalf("unexpected confirmation link %q", link.Path)
	}
	unchanged, err := model.Query[members.Member]().Where("email", "=", "mia@members.test").Exists(client.Context())
	if err != nil || !unchanged {
		t.Fatalf("email changed before the link was opened (err %v)", err)
	}

	// Opened on another device, signed out.
	client.NewBrowser().Get(link.Path).AssertRedirect("/members/account")
	row, err := model.Query[members.Member]().Where("email", "=", "mia.new@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if row.EmailVerifiedAt == nil {
		t.Fatal("the confirmed address should count as verified")
	}
	client.NewBrowser().Get(link.Path).AssertRedirect("/members/login")

	mia.Get("/members/account").AssertOK()
	client.NewBrowser().Post("/members/login", url.Values{"email": {"mia.new@members.test"}, "password": {"Password123"}}).
		AssertRedirect("/members/account")
}

func TestPublicPagesShareTheSiteHeaderFlags(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ned := signedInMember(t, client, &admin, "Ned", "ned@members.test")

	client.NewBrowser().Get("/members/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("member_auth.enabled", true).Equals("member_auth.member", nil).Equals("support_page", false).Etc()
	})
	ned.Get("/members/account").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("member_auth.member.name", "Ned").Equals("member.has_password", true).Etc()
	})
}
