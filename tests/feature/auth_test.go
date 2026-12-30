package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/auth/social"
	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/internal/loginsec"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
	"app/tests"
)

func TestGuestIsRedirectedFromDashboard(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	client.Get("/admin/dashboard").AssertRedirect("/login")
}

func TestUserCanLogInAndOut(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	hashed, err := hash.Make(client.Context(), "Secret123")
	if err != nil {
		t.Fatal(err)
	}
	user := client.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.Email = "login@example.com"
		u.Password = hashed
	}))

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"Secret123"},
	}).AssertRedirect("/admin/dashboard").AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}

func TestLoginSaysTheCaptchaCouldNotBeCheckedWhenTheProviderIsUnreachable(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", turnstileOn)
	login := map[string]any{"email": "admin@example.com", "password": "Admin123", "captcha_token": "token"}

	turnstile := httpclienttest.New(client).
		Respond("challenges.cloudflare.com/*", httpclienttest.FailedConnection())
	client.PostJSON("/login", login).
		AssertInvalidMessage("captcha_token", "The captcha couldn't be checked right now. Please try again.").AssertGuest()
	turnstile.AssertSentCount(2)
}

func TestLoginRejectsACaptchaTheProviderTurnsDown(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", turnstileOn)
	login := map[string]any{"email": "admin@example.com", "password": "Admin123", "captcha_token": "token"}

	httpclienttest.New(client).
		Respond("challenges.cloudflare.com/*", httpclienttest.JSON(map[string]any{"success": false}))
	client.PostJSON("/login", login).
		AssertInvalidMessage("captcha_token", "Captcha verification failed.").AssertGuest()
}

func TestARememberedSignInEndsAfterTheMaximumAgeEvenWhenActive(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/admin/dashboard").AssertCookiePresent("signed_in")

	// The session idles out overnight; remember-me restores it within the 7 days.
	client.Travel(6 * 24 * time.Hour)
	client.Get("/admin/dashboard").AssertOK().AssertAuthenticatedAs(&admin)

	client.Travel(24*time.Hour + loginsec.SessionGrace)
	client.Get("/admin/dashboard").AssertRedirect("/login").AssertGuest().
		AssertCookieExpired("remember_web").AssertCookieExpired("signed_in")
	client.Get("/admin/dashboard").AssertRedirect("/login")
}

// agedSignIn is a browser that signed in as admin@example.com with password
// past days ago, kept in use since.
func agedSignIn(client *laraveltest.Client, past time.Duration) *laraveltest.Client {
	browser := client.NewBrowser()
	browser.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/admin/dashboard")
	client.Travel(7*24*time.Hour - time.Hour)
	browser.Get("/admin/dashboard").AssertOK()
	client.Travel(time.Hour + past)
	return browser
}

func TestAnAgedSignInKeepsWorkingForAWhileThenLeadsBackToThePage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}
	browser := agedSignIn(client, 20*time.Minute)

	if _, err := actions.PruneDevices(client.Context()); err != nil {
		t.Fatal(err)
	}
	browser.Get("/admin/dashboard").AssertOK().AssertAuthenticatedAs(&admin).AssertProp("sign_in.aged", true)
	client.Travel(10 * time.Minute)
	browser.Get("/admin/tasks?status=open").AssertRedirect("/login").AssertGuest().AssertCookieExpired("remember_web")
	browser.Post("/login", login).AssertRedirect("/admin/tasks?status=open")
	browser.Get("/admin/tasks").AssertOK().AssertProp("sign_in.aged", false)

	// A submit or the notification stream leads back to the page it came from.
	browser = agedSignIn(client, 31*time.Minute)
	browser.WithHeader("Referer", "http://example.com/admin/tasks").WithHeader("Accept", "text/event-stream").
		Get("/admin/notifications/stream").AssertUnauthorized().AssertGuest()
	browser.Post("/login", login).AssertRedirect("/admin/tasks")
	browser = agedSignIn(client, 31*time.Minute)
	browser.WithHeader("Referer", "http://example.com/admin/tasks").Post("/admin/tasks", nil).AssertRedirect("/login").AssertGuest()
	browser.Post("/login", login).AssertRedirect("/admin/tasks")
}

func TestSigningInAgainLeadsBackToThePageHoweverItIsDone(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}
	browser := agedSignIn(client, 5*time.Minute)
	again := func() {
		t.Helper()
		browser.WithHeader("Referer", "http://example.com/admin/tasks").Post("/login/again", nil).AssertRedirect("/admin/tasks")
	}

	again()
	browser.Get("/admin/tasks").AssertRedirect("/login").AssertGuest()
	// Another tab's notification stream reconnects meanwhile.
	browser.WithHeader("Accept", "text/event-stream").Get("/admin/notifications/stream").AssertUnauthorized()
	browser.FakeSocial(social.Google, &social.Profile{
		Provider: social.Google, ID: "google-admin", Email: "admin@example.com", EmailVerified: true,
	}).Get("/auth/google/callback").AssertRedirect("/admin/tasks")
	if rows := userSessions(t, client, admin.ID); len(rows) != 1 {
		t.Fatalf("expected the new sign-in in place of the aged one, got %d rows", len(rows))
	}

	// Another tab still asking doesn't end the new sign-in.
	again()
	browser.Get("/admin/tasks").AssertOK().AssertAuthenticatedAs(&admin)

	secret := enableTwoFactor(t, client, &admin)
	browser = client.NewBrowser()
	browser.Get("/admin/tasks").AssertRedirect("/login")
	browser.Post("/login", login).AssertRedirect("/two-factor/challenge")
	browser.Post("/two-factor/challenge", url.Values{"code": {totpNow(t, client, secret)}}).AssertRedirect("/admin/tasks")
}

func TestLoginExpireBringsSignInsCloseToTheirEnd(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t),
		laraveltest.Env(map[string]string{"APP_ENV": "local", "SESSION_DRIVER": "database"}))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	tenant := tests.ProvisionAcme(t, client)
	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	// A workspace's sign-ins end by its own maximum age, not the platform's 7 days.
	if err := settings.Put(ctx, loginsec.KeySessionMaxDays, "1"); err != nil {
		t.Fatal(err)
	}

	platform, acme := client.NewBrowser(), client.NewBrowser()
	platform.Post(platformURL+"/login", url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}).
		AssertRedirect(platformURL + "/platform/dashboard")
	acme.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	acme.Get(acmeURL+"/admin/dashboard").AssertProp("sign_in.aged", false)

	client.Command("login:expire").AssertSuccessful()
	platform.Get(platformURL+"/platform/dashboard").AssertOK().AssertProp("sign_in.aged", true)
	acme.Get(acmeURL+"/admin/dashboard").AssertOK().AssertProp("sign_in.aged", true)
	client.Command("login:expire --minutes=0").AssertSuccessful()
	platform.Get(platformURL + "/platform/dashboard").AssertRedirect(platformURL + "/login")
	acme.Get(acmeURL + "/admin/dashboard").AssertRedirect(acmeURL + "/login")

	tests.New(t).Command("login:expire").AssertFailed()
}

func TestLoginExpireWorksWithTenancyOff(t *testing.T) {
	t.Parallel()
	browser, _ := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{"APP_ENV": "local", "SESSION_DRIVER": "database"}))
	browser.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}}).AssertRedirect("/admin/dashboard")
	browser.Command("login:expire").AssertSuccessful()
	browser.Get("/admin/dashboard").AssertOK().AssertProp("sign_in.aged", true)
}

func TestARememberMeCookieWithoutItsSignInTimeIsTurnedAway(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")

	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/admin/dashboard")
	client.Travel(3 * time.Hour)

	client.WithCookie("signed_in", "").Get("/admin/dashboard").AssertRedirect("/login").AssertGuest()
}

func TestExpiringOneBrowserKeepsTheUsersOtherRememberedBrowsers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"}}

	early := client.NewBrowser()
	early.Post("/login", login).AssertRedirect("/admin/dashboard")
	client.Travel(5 * 24 * time.Hour)
	later := client.NewBrowser()
	later.Post("/login", login).AssertRedirect("/admin/dashboard")

	client.Travel(3 * 24 * time.Hour)
	early.Get("/admin/dashboard").AssertRedirect("/login")
	later.Get("/admin/dashboard").AssertOK().AssertAuthenticatedAs(&admin)
}

func TestTheMaximumSignInAgeIsBounded(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	policy := url.Values{
		"min_password_length": {"8"}, "lockout_attempts": {"5"}, "lockout_minutes": {"1"},
		"operation_days": {"90"}, "security_days": {"365"},
	}

	for _, days := range []string{"0", "91"} {
		policy.Set("session_max_days", days)
		client.ActingAs(&admin).Put("/admin/login-security", policy).AssertInvalid("session_max_days")
	}
}

func TestLoginFollowsALooserLockoutPolicy(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	if err := settings.Put(client.Context(), loginsec.KeyLockoutAttempts, "7"); err != nil {
		t.Fatal(err)
	}
	guess := map[string]any{"email": "admin@example.com", "password": "wrong-guess"}
	for range 7 {
		client.PostJSON("/login", guess).AssertInvalidMessage("email", "These credentials do not match our records.")
	}
	client.PostJSON("/login", guess).AssertInvalidMessage("email", "Too many login attempts. Please try again later.")
}

func TestPermissionMiddlewareDeniesArticlesWithoutPermission(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	user := client.Create(factories.User)
	client.ActingAs(&user).Get("/admin/articles").AssertForbidden()
}

func TestMenusOnlyListPagesTheUserMayOpen(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Get("/admin/dashboard").
		AssertOK().
		AssertInertia("admin/Dashboard").
		AssertProp("menus.0.href", "/admin/dashboard").
		AssertProp("menus.1.href", "/admin/articles").
		AssertProp("menus.1.section", "Content").
		AssertProp("menus.2.href", "/admin/tasks").
		AssertProp("menus.3.href", "/admin/announcements").
		AssertProp("menus.4.href", "/admin/media").
		AssertProp("menus.5.href", "/admin/members").
		AssertProp("menus.5.section", "Customers").
		AssertProp("menus.6.href", "/admin/dictionaries").
		AssertProp("menus.6.section", "Configuration").
		AssertProp("menus.7.href", "/admin/settings").
		AssertProp("menus.8.href", "/admin/billing").
		AssertProp("menus.8.section", "Billing").
		AssertProp("menus.9.href", "/admin/wallet").
		AssertProp("menus.10.href", "/admin/billing/plan").
		AssertProp("menus.11.href", "/admin/payments").
		AssertProp("menus.12.href", "/admin/payments/statements").
		AssertProp("menus.13.href", "/admin/payments/credentials").
		AssertProp("menus.14.href", "/admin/payments/products").
		AssertProp("menus.15.href", "/admin/notifications").
		AssertProp("menus.15.account", true).
		AssertProp("menus.16.href", "/admin/profile").
		AssertProp("menus.16.account", true).
		AssertPropMissing("menus.17")
}
