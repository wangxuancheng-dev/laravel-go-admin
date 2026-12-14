package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/model"

	"app/internal/i18n"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
)

func TestAPIQuotaReturns429WhenATokenPassesItsPerMinuteLimit(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	_ = provisionAcme(t, client)

	if err := quota.SaveMatrix(client.Context(), map[string]quota.Limits{
		"free":       {quota.APIPerMinute: 1},
		"pro":        {quota.APIPerMinute: 1},
		"enterprise": {quota.APIPerMinute: 1},
	}); err != nil {
		t.Fatal(err)
	}
	quota.Invalidate(client.Context())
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

func TestPlanLimitsPersistOnPlatformAndKeepNewLimitsAtTheirDefaults(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })

	saved := map[string]quota.Limits{
		"free":       {quota.APIPerMinute: 11, quota.APIPerDay: 111, quota.LogDays: 7},
		"pro":        {quota.APIPerMinute: 22, quota.APIPerDay: 222},
		"enterprise": {quota.APIPerMinute: 33},
	}
	if err := quota.SaveMatrix(client.Context(), saved); err != nil {
		t.Fatal(err)
	}
	quota.Invalidate(client.Context())
	got := quota.Matrix(client.Context())
	if got["free"][quota.APIPerMinute] != 11 || got["pro"][quota.APIPerDay] != 222 || got["enterprise"][quota.Users] != 0 {
		t.Fatalf("saved values didn't come back: %v", got)
	}
	if got["free"][quota.LogDays] != 30 {
		t.Fatalf("log days %d, want raised to the limit's minimum of 30", got["free"][quota.LogDays])
	}

	// A limit a newer module declares, with no saved row, keeps its default.
	if _, err := model.Query[models.PlanLimit]().Where("slug", "=", quota.Users).Delete(tenancy.Platform(client.Context())); err != nil {
		t.Fatal(err)
	}
	quota.Invalidate(client.Context())
	quota.EnsureLoaded(client.Context())
	if got := quota.ForPlan(client.Context(), "free")[quota.Users]; got != 3 {
		t.Fatalf("free users %d, want the module default 3", got)
	}
}

func TestTokenIssueFollowsTheLoginLockoutPolicy(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/login-security", url.Values{
		"min_password_length": {"10"}, "lockout_attempts": {"2"}, "lockout_minutes": {"5"}, "session_max_days": {"7"},
		"operation_days": {"60"}, "security_days": {"180"},
	}).AssertInvalid("lockout_attempts")
	as.Put("/login-security", url.Values{
		"min_password_length": {"10"}, "lockout_attempts": {"3"}, "lockout_minutes": {"5"}, "session_max_days": {"7"},
		"operation_days": {"60"}, "security_days": {"180"},
	}).AssertRedirect("/login-security")

	guess := map[string]any{"email": "admin@example.com", "password": "wrong-guess"}
	locked := i18n.T(context.Background(), "auth.login_throttled")
	credentials := i18n.T(context.Background(), "auth.credentials")
	client.PostJSON("/api/v1/tokens", guess).AssertInvalidMessage("email", credentials)
	// The sign-in page adds to the same counter.
	client.PostJSON("/login", guess).AssertInvalid("email")
	client.PostJSON("/api/v1/tokens", guess).AssertInvalidMessage("email", credentials)
	client.PostJSON("/api/v1/tokens", guess).AssertInvalidMessage("email", locked)
	client.PostJSON("/login", guess).AssertInvalidMessage("email", locked)
}

func TestSignInLockoutHoldsAcrossIPs(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	guess := map[string]any{"email": "admin@example.com", "password": "wrong-guess"}
	locked := i18n.T(context.Background(), "auth.login_throttled")
	credentials := i18n.T(context.Background(), "auth.credentials")

	// Four guesses from each address stay under the per-IP lockout of five.
	for i := range 5 {
		from := client.NewBrowser().WithIP(fmt.Sprintf("198.51.100.%d", i+1))
		for range 4 {
			from.PostJSON("/api/v1/tokens", guess).AssertInvalidMessage("email", credentials)
		}
	}
	fresh := client.NewBrowser().WithIP("203.0.113.9")
	fresh.PostJSON("/login", guess).AssertInvalidMessage("email", locked)
	fresh.PostJSON("/api/v1/tokens", map[string]any{"email": "admin@example.com", "password": "password"}).
		AssertInvalidMessage("email", locked)
	// Another address is unaffected.
	fresh.PostJSON("/api/v1/tokens", map[string]any{"email": "other@example.com", "password": "wrong-guess"}).
		AssertInvalidMessage("email", credentials)
}
