package payments

import (
	"strings"
	"sync"
	"testing"

	"app/internal/module"
)

func TestValidateCredentialFieldsRejectsUnknownKeys(t *testing.T) {
	t.Parallel()
	err := validateCredentialFields("not-a-provider", map[string]string{"merchant_sn": "M1"}, nil)
	if err == nil {
		t.Fatal("expected error when submitting fields for a provider with no declaration")
	}
}

func TestValidateCredentialFieldsRejectsPrivateGateways(t *testing.T) {
	t.Parallel()
	registerFieldsFake()
	err := validateCredentialFields("fieldsfake", map[string]string{
		"merchant_sn": "M1", "api_secret": "s", "gateway": "http://169.254.169.254/",
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "private") {
		t.Fatalf("expected gateway SSRF rejection, got %v", err)
	}
}

func TestPublicCredentialFieldsMasksSecrets(t *testing.T) {
	t.Parallel()
	fields, secrets := publicCredentialFields("unknown-channel", CredentialConfig{
		"merchant_sn": "M1",
		"api_secret":  "sekrit",
		"gateway":     "https://gw",
	})
	if fields["merchant_sn"] != "M1" || fields["gateway"] != "https://gw" {
		t.Fatalf("fields=%#v", fields)
	}
	if fields["api_secret"] != "" {
		t.Fatal("api_secret must not be exposed")
	}
	if len(secrets) != 1 || secrets[0] != "api_secret" {
		t.Fatalf("secrets=%#v", secrets)
	}
}

func TestValidateCredentialFieldsRequiredOnCreate(t *testing.T) {
	t.Parallel()
	registerFieldsFake()
	err := validateCredentialFields("fieldsfake", map[string]string{"merchant_sn": "M1", "gateway": "https://g"}, nil)
	if err == nil {
		t.Fatal("expected api_secret required")
	}
	err = validateCredentialFields("fieldsfake", map[string]string{
		"merchant_sn": "M1", "api_secret": "s", "gateway": "https://g",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = validateCredentialFields("fieldsfake", map[string]string{
		"merchant_sn": "M1", "api_secret": "", "gateway": "https://g",
	}, CredentialConfig{"api_secret": "kept"})
	if err != nil {
		t.Fatal(err)
	}
}

// registerFieldsFake adds a channel with a required secret and a gateway.
var registerFieldsFake = sync.OnceFunc(func() {
	module.Register(module.Module{Name: "fieldsfake", PaymentProviders: []module.PaymentProvider{{
		Name: "fieldsfake",
		CredentialFields: []module.PaymentCredentialField{
			{Key: "merchant_sn", Required: true},
			{Key: "api_secret", Secret: true, Required: true},
			{Key: "gateway", Required: true},
		},
	}}})
})
