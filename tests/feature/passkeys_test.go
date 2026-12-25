package feature_test

import (
	"testing"

	"app/tests"
)

func TestConditionalPasskeyOptionsNeedNoEmail(t *testing.T) {
	t.Parallel()
	client := tests.New(t)

	client.PostJSON("/passkeys/login/conditional-options", map[string]any{}).
		AssertOK().
		AssertJSONPath("mediation", "conditional")
}

func TestPasskeyRegistrationRequiresADiscoverableCredential(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "admin@example.com")
	as := client.ActingAs(&user)
	as.PostJSON("/admin/profile/passkeys/options", map[string]any{}).
		AssertInvalid("current_password")
	as.PostJSON("/admin/profile/passkeys/options", map[string]any{"current_password": "Admin123"}).
		AssertOK().
		AssertJSONPath("publicKey.authenticatorSelection.residentKey", "required").
		AssertJSONPath("publicKey.authenticatorSelection.requireResidentKey", true)
}

func TestPasskeyRegistrationRequiresTwoFactorReauthentication(t *testing.T) {
	t.Parallel()
	client, user := seeded(t, "admin@example.com")
	secret := enableTwoFactor(t, client, &user)
	as := client.ActingAs(&user)

	as.PostJSON("/admin/profile/passkeys/options", map[string]any{"current_password": "Admin123"}).
		AssertInvalid("code")
	as.PostJSON("/admin/profile/passkeys/options", map[string]any{
		"current_password": "Admin123",
		"code":             totpNow(t, client, secret),
	}).AssertOK()
}
