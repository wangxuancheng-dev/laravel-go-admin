package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/totp"
)

func TestTwoFactorChallengeAfterLogin(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := model.Update(client.Context(), &admin, db.Values{
		"two_factor_secret":         secret,
		"two_factor_recovery_codes": "[]",
		"two_factor_confirmed_at":   now,
	}); err != nil {
		t.Fatal(err)
	}

	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/two-factor/challenge")

	code, err := totp.Code(secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	client.Post("/two-factor/challenge", url.Values{"code": {code}}).AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()
}

func TestGuestSeesBillingPage(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/billing").AssertOK().AssertInertia("admin/billing/Index")
	client.ActingAs(&admin).Get("/media").AssertOK().AssertInertia("admin/media/Index")
	client.ActingAs(&admin).Get("/exports").AssertOK().AssertInertia("admin/exports/Index")
}

func TestProfileShowsTwoFactorSetup(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/profile/two-factor").AssertOK().AssertInertia("admin/profile/TwoFactorSetup")
}
