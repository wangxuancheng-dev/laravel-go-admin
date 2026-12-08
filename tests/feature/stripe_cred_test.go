package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/modules/payments"
)

// seedStripeCred stores an active platform Stripe credential for billing tests.
func seedStripeCred(t *testing.T, client *laraveltest.Client, apiBase string, extra map[string]string) {
	t.Helper()
	fields := payments.CredentialConfig{
		"secret_key":     "sk_test",
		"webhook_secret": "whsec_test",
	}
	if apiBase != "" {
		fields["api_base"] = apiBase
	}
	for k, v := range extra {
		fields[k] = v
	}
	payments.SeedCredential(t, client.Context(), "Stripe test", "stripe", "USD", fields)
}
