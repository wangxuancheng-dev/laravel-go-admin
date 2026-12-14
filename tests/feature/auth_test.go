package feature_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/httpclienttest"

	"app/database/factories"
	"app/internal/i18n"
	"app/models"
	"app/tests"
)

func TestGuestIsRedirectedFromDashboard(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	client.Get("/dashboard").AssertRedirect("/login")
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
	}).AssertRedirect("/dashboard").AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}

func TestLoginSaysTheCaptchaCouldNotBeCheckedWhenTheProviderIsUnreachable(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", turnstileOn)
	login := map[string]any{"email": "admin@example.com", "password": "Admin123", "captcha_token": "token"}

	turnstile := httpclienttest.New(client).
		Respond("challenges.cloudflare.com/*", httpclienttest.FailedConnection())
	client.PostJSON("/login", login).
		AssertInvalidMessage("captcha_token", i18n.T(context.Background(), "auth.captcha_unavailable")).AssertGuest()
	turnstile.AssertSentCount(2)
}

func TestLoginRejectsACaptchaTheProviderTurnsDown(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", turnstileOn)
	login := map[string]any{"email": "admin@example.com", "password": "Admin123", "captcha_token": "token"}

	httpclienttest.New(client).
		Respond("challenges.cloudflare.com/*", httpclienttest.JSON(map[string]any{"success": false}))
	client.PostJSON("/login", login).
		AssertInvalidMessage("captcha_token", i18n.T(context.Background(), "auth.captcha_failed")).AssertGuest()
}

func TestARememberedSignInEndsAfterTheMaximumAgeEvenWhenActive(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/dashboard").AssertCookiePresent("signed_in")

	// The session idles out overnight; remember-me restores it within the 7 days.
	client.Travel(6 * 24 * time.Hour)
	client.Get("/dashboard").AssertOK().AssertAuthenticatedAs(&admin)

	client.Travel(24 * time.Hour)
	client.Get("/dashboard").AssertRedirect("/login").AssertGuest().
		AssertCookieExpired("remember_web").AssertCookieExpired("signed_in")
	client.Get("/dashboard").AssertRedirect("/login")
}

func TestARememberMeCookieWithoutItsSignInTimeIsTurnedAway(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")

	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/dashboard")
	client.Travel(3 * time.Hour)

	client.WithCookie("signed_in", "").Get("/dashboard").AssertRedirect("/login").AssertGuest()
}

func TestExpiringOneBrowserKeepsTheUsersOtherRememberedBrowsers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	login := url.Values{"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"}}

	early := client.NewBrowser()
	early.Post("/login", login).AssertRedirect("/dashboard")
	client.Travel(5 * 24 * time.Hour)
	later := client.NewBrowser()
	later.Post("/login", login).AssertRedirect("/dashboard")

	client.Travel(3 * 24 * time.Hour)
	early.Get("/dashboard").AssertRedirect("/login")
	later.Get("/dashboard").AssertOK().AssertAuthenticatedAs(&admin)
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
		client.ActingAs(&admin).Put("/login-security", policy).AssertInvalid("session_max_days")
	}
}

func TestPermissionMiddlewareDeniesArticlesWithoutPermission(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	user := client.Create(factories.User)
	client.ActingAs(&user).Get("/articles").AssertForbidden()
}

func TestMenusOnlyListPagesTheUserMayOpen(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Get("/dashboard").
		AssertOK().
		AssertInertia("admin/Dashboard").
		AssertProp("menus.0.href", "/dashboard").
		AssertProp("menus.1.href", "/articles").
		AssertProp("menus.1.section", "Content").
		AssertProp("menus.2.href", "/tasks").
		AssertProp("menus.3.href", "/announcements").
		AssertProp("menus.4.href", "/media").
		AssertProp("menus.5.href", "/dictionaries").
		AssertProp("menus.5.section", "Configuration").
		AssertProp("menus.6.href", "/settings").
		AssertProp("menus.7.href", "/billing").
		AssertProp("menus.7.section", "Billing").
		AssertProp("menus.8.href", "/wallet").
		AssertProp("menus.9.href", "/billing/plan").
		AssertProp("menus.10.href", "/members").
		AssertProp("menus.11.href", "/payments").
		AssertProp("menus.12.href", "/payments/statements").
		AssertProp("menus.13.href", "/payments/credentials").
		AssertProp("menus.14.href", "/payments/products").
		AssertProp("menus.15.href", "/notifications").
		AssertProp("menus.15.account", true).
		AssertProp("menus.16.href", "/profile").
		AssertProp("menus.16.account", true).
		AssertPropMissing("menus.17")
}
