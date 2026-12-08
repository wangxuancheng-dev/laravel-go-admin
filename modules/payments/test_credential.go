package payments

import (
	"context"
	"testing"

	"go.laravel.com/model"
)

// SeedCredential creates an active payment credential for tests.
func SeedCredential(t testing.TB, ctx context.Context, name, provider, currency string, fields CredentialConfig) Credential {
	t.Helper()
	if currency == "" {
		currency = "USD"
	}
	sealed, err := SealConfig(ctx, fields)
	if err != nil {
		t.Fatal(err)
	}
	cred := Credential{
		Name: name, Provider: provider, Currency: currency,
		Config: sealed, Status: CredentialActive,
	}
	if err := model.Create(ctx, &cred); err != nil {
		t.Fatal(err)
	}
	return cred
}

// SeedStripeCredential stores a platform Stripe credential for billing tests.
func SeedStripeCredential(t testing.TB, ctx context.Context, secretKey, webhookSecret, apiBase string) Credential {
	t.Helper()
	fields := CredentialConfig{
		"secret_key":     secretKey,
		"webhook_secret": webhookSecret,
	}
	if apiBase != "" {
		fields["api_base"] = apiBase
	}
	return SeedCredential(t, ctx, "Stripe test", "stripe", "USD", fields)
}
