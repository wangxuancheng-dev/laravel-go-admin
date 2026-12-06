package feature_test

import (
	"net/http"
	"testing"

	"app/internal/quota"
	"app/internal/tenancy"
)

func TestAPIQuotaReturns429WhenATokenPassesItsPerMinuteLimit(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	_ = provisionAcme(t, client)

	if err := quota.SaveMatrix(client.Context(), map[string]quota.Limits{
		"free":       {PerMinute: 1, PerDay: 0},
		"pro":        {PerMinute: 1, PerDay: 0},
		"enterprise": {PerMinute: 1, PerDay: 0},
	}); err != nil {
		t.Fatal(err)
	}
	quota.Invalidate()
	quota.EnsureLoaded(client.Context())

	api := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")
	api.GetJSON(acmeURL + "/api/v1/me").AssertOK()
	body := api.GetJSON(acmeURL + "/api/v1/me").AssertStatus(http.StatusTooManyRequests).JSON[map[string]any]()
	if body["limit"] != "per_minute" {
		t.Fatalf("expected per_minute limit, got %#v", body)
	}

	// Another token of the same tenant has a minute of its own.
	other := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")
	other.GetJSON(acmeURL + "/api/v1/me").AssertOK()
}

func TestAPIQuotaMatrixPersistsOnPlatform(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })

	want := map[string]quota.Limits{
		"free":       {PerMinute: 11, PerDay: 111},
		"pro":        {PerMinute: 22, PerDay: 222},
		"enterprise": {PerMinute: 33, PerDay: 0},
	}
	if err := quota.SaveMatrix(client.Context(), want); err != nil {
		t.Fatal(err)
	}
	quota.Invalidate()
	got := quota.Matrix(client.Context())
	for plan, limits := range want {
		if got[plan] != limits {
			t.Fatalf("plan %s: got %#v want %#v", plan, got[plan], limits)
		}
	}
}
