package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

// Helpers shared with plugin modules' tests live in app/tests.
var (
	seeded        = tests.Seeded
	userWith      = tests.UserWith
	tenancyOn     = tests.TenancyOn
	tenantStorage = tests.TenantStorage
	provisionAcme = tests.ProvisionAcme
	acmeOwner     = tests.AcmeOwner
	onPlan        = tests.OnPlan
)

const (
	platformURL = tests.PlatformURL
	acmeURL     = tests.AcmeURL
)

// apiToken signs in through the API and returns a client carrying the token.
func apiToken(t *testing.T, client *laraveltest.Client, email, password string) *laraveltest.Client {
	t.Helper()
	return apiTokenAt(t, client, "/api/v1/tokens", email, password)
}

// apiTokenAt is apiToken against a full token URL, such as a tenant host's.
func apiTokenAt(t *testing.T, client *laraveltest.Client, tokenURL, email, password string) *laraveltest.Client {
	t.Helper()
	token := client.PostJSON(tokenURL, map[string]string{"email": email, "password": password}).
		AssertOK().JSON[struct {
		Token string `json:"token"`
	}]().Token
	return client.NewBrowser().WithToken(token)
}
