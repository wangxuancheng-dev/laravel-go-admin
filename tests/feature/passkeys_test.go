package feature_test

import (
	"testing"

	"app/tests"
)

func TestConditionalPasskeyOptionsNeedNoEmail(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/passkeys/login/conditional-options", map[string]any{}).
		AssertOK().
		AssertJSONPath("mediation", "conditional")
}

func TestPasskeyRegistrationRequiresADiscoverableCredential(t *testing.T) {
	client, user := seeded(t, "admin@example.com")
	client.ActingAs(&user).PostJSON("/profile/passkeys/options", map[string]any{}).
		AssertOK().
		AssertJSONPath("publicKey.authenticatorSelection.residentKey", "required").
		AssertJSONPath("publicKey.authenticatorSelection.requireResidentKey", true)
}
