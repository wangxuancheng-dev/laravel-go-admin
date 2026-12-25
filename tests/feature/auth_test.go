package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/httpclienttest"

	"app/database/factories"
	"app/models"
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

	client.Travel(24 * time.Hour)
	client.Get("/admin/dashboard").AssertRedirect("/login").AssertGuest().
		AssertCookieExpired("remember_web").AssertCookieExpired("signed_in")
	client.Get("/admin/dashboard").AssertRedirect("/login")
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
		AssertProp("menus.5.href", "/admin/dictionaries").
		AssertProp("menus.5.section", "Configuration").
		AssertProp("menus.6.href", "/admin/settings").
		AssertProp("menus.7.href", "/admin/billing").
		AssertProp("menus.7.section", "Billing").
		AssertProp("menus.8.href", "/admin/wallet").
		AssertProp("menus.9.href", "/admin/billing/plan").
		AssertProp("menus.10.href", "/admin/members").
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
