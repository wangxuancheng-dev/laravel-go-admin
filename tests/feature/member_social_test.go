package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/modules/members"
)

var memberGoogle = laraveltest.Env(map[string]string{
	"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "secret", "MEMBER_SOCIAL_LOGINS": "google, github",
})

const googleBack = "/members/auth/google/callback"

func googleAccount(id, email string, verified bool) *social.Profile {
	return &social.Profile{ID: id, Name: "Uma", Email: email, EmailVerified: verified}
}

func TestAMemberSignsUpAndBackInWithAnOutsideAccount(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", memberGoogle)

	client.NewBrowser().Get("/members/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		// GitHub is named but has no credentials.
		props.Count("social_providers", 1).Equals("social_providers.0", "google").Etc()
	})
	away := client.NewBrowser().WithoutRedirects().Get("/members/auth/google/redirect")
	if to, err := url.Parse(away.Header.Get("Location")); err != nil || !strings.HasSuffix(to.Query().Get("redirect_uri"), googleBack) {
		t.Fatalf("sent to %q (err %v), want Google with the members' callback", away.Header.Get("Location"), err)
	}

	first := client.NewBrowser().FakeSocial(social.Google, googleAccount("g-1", "uma@members.test", true))
	first.Get(googleBack).AssertRedirect("/members/account")
	first.Get("/members/account").AssertOK()
	first.Get("/admin/dashboard").AssertRedirect("/login")

	// The account is matched by its id, even once its email changes.
	client.NewBrowser().FakeSocial(social.Google, googleAccount("g-1", "moved@members.test", true)).
		Get(googleBack).AssertRedirect("/members/account")
	rows, err := model.Query[members.Member]().Where("provider_id", "=", "g-1").Get(client.Context())
	if err != nil || len(rows) != 1 || rows[0].Email != "uma@members.test" {
		t.Fatalf("members = %+v (err %v), want the one account", rows, err)
	}

	client.ActingAs(&admin).Put("/admin/members/"+strconv.FormatInt(rows[0].ID, 10), url.Values{
		"name": {"Uma"}, "email": {"uma@members.test"}, "status": {"disabled"}, "password": {""},
	}).AssertRedirect("/admin/members")
	first.Get("/members/account").AssertRedirect("/members/login")
	client.NewBrowser().FakeSocial(social.Google, googleAccount("g-1", "uma@members.test", true)).
		Get(googleBack).AssertRedirect("/members/login")
}

func TestAnOutsideAccountLinksOnlyByAnEmailBothSidesVerified(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", memberGoogle)
	client.NewBrowser().Post("/members/register", url.Values{
		"name": {"Squatter"}, "email": {"vic@members.test"},
		"password": {"Password123"}, "password_confirmation": {"Password123"},
	}).AssertRedirect("/members/verify-email")
	client.ActingAs(&admin).Post("/admin/members", url.Values{
		"name": {"Wes"}, "email": {"wes@members.test"}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")

	refused := func(profile *social.Profile) {
		t.Helper()
		client.NewBrowser().FakeSocial(social.Google, profile).Get(googleBack).AssertRedirect("/members/login")
		client.AssertDatabaseMissing("members", db.Values{"provider_id": profile.ID})
	}
	refused(googleAccount("g-vic", "vic@members.test", true))
	refused(googleAccount("g-fake", "wes@members.test", false))

	client.NewBrowser().FakeSocial(social.Google, googleAccount("g-wes", "wes@members.test", true)).
		Get(googleBack).AssertRedirect("/members/account")
	client.AssertDatabaseHas("members", db.Values{"email": "wes@members.test", "provider_id": "g-wes"})
	refused(googleAccount("g-other", "wes@members.test", true))
}

func TestMemberSocialSignInIsOffUntilNamed(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "secret",
	}))
	client.Get("/members/auth/google/redirect").AssertNotFound()
	client.FakeSocial(social.Google, googleAccount("g-1", "uma@members.test", true)).Get(googleBack).AssertNotFound()
}
