package totp_test

import (
	"testing"
	"time"

	"app/internal/totp"
)

func TestRoundTrip(t *testing.T) {
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0).UTC()
	code, err := totp.Code(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if !totp.Validate(secret, code, 1, now) {
		t.Fatalf("expected %s to validate", code)
	}
	if totp.Validate(secret, "000000", 0, now) {
		t.Fatal("wrong code should fail")
	}
	uri := totp.ProvisioningURI(secret, "admin@example.com", "Laravel Go Admin")
	if uri == "" {
		t.Fatal("empty uri")
	}
}
