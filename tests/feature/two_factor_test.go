package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/internal/totp"
	"app/models"
)

func enableTwoFactor(t *testing.T, client *laraveltest.Client, user *models.User) string {
	t.Helper()
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(client.Context(), user, db.Values{
		"two_factor_secret":         secret,
		"two_factor_recovery_codes": []string{},
		"two_factor_confirmed_at":   date.Now(client.Context()).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	return secret
}

func TestTwoFactorChallengeAfterLogin(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	secret := enableTwoFactor(t, client, &admin)

	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"}, "remember": {"1"},
	}).AssertRedirect("/two-factor/challenge")

	code, err := totp.Code(secret, date.Now(client.Context()).UTC())
	if err != nil {
		t.Fatal(err)
	}
	client.Post("/two-factor/challenge", url.Values{"code": {code}}).AssertRedirect("/admin/dashboard")
	client.Get("/admin/dashboard").AssertOK()
}

func TestTwoFactorChallengeDoesNotFollowAForeignConsole(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	secret := enableTwoFactor(t, client, &admin)
	code, err := totp.Code(secret, date.Now(client.Context()).UTC())
	if err != nil {
		t.Fatal(err)
	}

	client.WithSession(map[string]any{
		"two_factor:id": admin.ID, "two_factor:remember": false, "two_factor:console": "tenant:99",
	}).Post("/two-factor/challenge", url.Values{"code": {code}}).
		AssertRedirect("/login")
}

func TestTenantUsersCanTurnOnTwoFactor(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	login := url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}
	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", login).AssertRedirect(acmeURL + "/admin/dashboard")

	secret, _ := twoFactorSetup(t, owner.Get(acmeURL+"/admin/profile/two-factor").AssertOK())
	owner.Post(acmeURL+"/admin/profile/two-factor", url.Values{
		"code": {totpNow(t, client, secret)}, "recovery_ack": {"1"},
	}).
		AssertRedirect("/admin/profile")

	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := model.Query[models.User]().Where("email", "=", "owner@acme.test").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !stored.HasTwoFactor() || stored.TwoFactorSecret.Value != secret {
		t.Fatal("the tenant user's two-factor secret wasn't stored")
	}
	client.NewBrowser().Post(acmeURL+"/login", login).AssertRedirect(acmeURL + "/two-factor/challenge")
}

func TestGuestSeesBillingPage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/admin/billing").AssertOK().AssertInertia("admin/billing/Index")
	client.ActingAs(&admin).Get("/admin/media").AssertOK().AssertInertia("admin/media/Index")
	client.ActingAs(&admin).Get("/admin/exports").AssertOK().AssertInertia("admin/exports/Index")
}

func TestProfileShowsTwoFactorSetup(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/admin/profile/two-factor").AssertOK().AssertInertia("admin/profile/TwoFactorSetup")
}

func TestTwoFactorChangesRevokeOtherSessionsAndRequireRecoveryAck(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	secret, _ := twoFactorSetup(t, as.Get("/admin/profile/two-factor").AssertOK())
	code := totpNow(t, client, secret)

	as.Post("/admin/profile/two-factor", url.Values{"code": {code}}).AssertInvalid("recovery_ack")
	as.Post("/admin/profile/two-factor", url.Values{"code": {code}, "recovery_ack": {"1"}}).AssertRedirect("/admin/profile")
	enabled := reloadUser(t, client, admin.ID)
	if enabled.SessionVersion != admin.SessionVersion+1 {
		t.Fatalf("session version after enable = %d, want %d", enabled.SessionVersion, admin.SessionVersion+1)
	}

	as.DeleteJSON("/admin/profile/two-factor", map[string]string{"code": totpNow(t, client, secret)}).AssertRedirect("/admin/profile")
	disabled := reloadUser(t, client, admin.ID)
	if disabled.SessionVersion != admin.SessionVersion+2 {
		t.Fatalf("session version after disable = %d, want %d", disabled.SessionVersion, admin.SessionVersion+2)
	}
}

func TestTwoFactorChallengeLocksAfterRepeatedWrongCodes(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	secret := enableTwoFactor(t, client, &admin)

	client.Post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"Admin123"},
	}).AssertRedirect("/two-factor/challenge")
	for range 5 {
		client.PostJSON("/two-factor/challenge", map[string]string{"code": "wrong"}).AssertInvalid("code")
	}

	code, err := totp.Code(secret, date.Now(client.Context()).UTC())
	if err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/two-factor/challenge", map[string]string{"code": code}).AssertInvalid("code")
	client.Get("/admin/dashboard").AssertRedirect("/login")
}

func TestAPITokenOTPGuessesAreLimited(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	secret := enableTwoFactor(t, client, &admin)
	login := map[string]string{"email": "admin@example.com", "password": "Admin123", "otp": "wrong"}

	for range 5 {
		client.PostJSON("/api/v1/tokens", login).AssertInvalid("otp")
	}
	code, err := totp.Code(secret, date.Now(client.Context()).UTC())
	if err != nil {
		t.Fatal(err)
	}
	login["otp"] = code
	client.PostJSON("/api/v1/tokens", login).AssertInvalid("otp")
}

func TestSocialLoginAsksForTheTwoFactorCode(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	enableTwoFactor(t, client, &admin)

	client.FakeSocial(social.Google, &social.Profile{
		Provider:      social.Google,
		ID:            "google-admin",
		Email:         "admin@example.com",
		EmailVerified: true,
	}).Get("/auth/google/callback").AssertRedirect("/two-factor/challenge")
	client.Get("/admin/dashboard").AssertRedirect("/login")
}
