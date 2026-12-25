package feature_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"go.laravel.com/model"

	"app/actions/tenants"
	"app/internal/features"
	"app/internal/tenancy"
	"app/models"
)

func TestCustomDomainVerificationAndRouting(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	platform := client.ActingAs(&admin)

	platform.PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code":           "acme",
		"name":           "Acme",
		"admin_name":     "Acme Admin",
		"admin_email":    "owner@acme.test",
		"admin_password": "AcmeSecret1",
	}).AssertRedirect(platformURL + "/platform/tenants/1")

	tenant, err := model.Query[models.Tenant]().Where("code", "=", "acme").First(client.Context())
	if err != nil {
		t.Fatalf("load tenant: %v", err)
	}

	// Add a pending custom domain.
	domain, err := tenants.AddDomain(client.Context(), tenant, "custom.acme.example")
	if err != nil {
		t.Fatalf("add domain: %v", err)
	}
	if domain.Status != models.DomainPending {
		t.Fatalf("expected pending status, got %q", domain.Status)
	}

	// Unverified custom domain must be rejected by host routing and TLS ask.
	client.Get("http://custom.acme.example/login").AssertNotFound()
	client.WithIP("127.0.0.1").Get(platformURL + "/internal/tls/ask?domain=custom.acme.example").AssertNotFound()

	// Stub DNS TXT to return the domain's verification token.
	restore := tenants.StubDNS(
		func(_ context.Context, host string) ([]string, error) {
			if host == tenants.DomainTXTPrefix+"custom.acme.example" {
				return []string{domain.VerificationToken}, nil
			}
			return nil, errors.New("not found")
		},
		func(_ context.Context, _ string) (string, error) {
			return "", errors.New("no cname")
		},
	)
	defer restore()

	// Platform operator triggers manual verification.
	platform.Post(fmt.Sprintf("%s/platform/tenants/%d/domains/%d/verify", platformURL, tenant.ID, domain.ID), nil).
		AssertRedirect(fmt.Sprintf("%s/platform/tenants/%d", platformURL, tenant.ID))

	// Verified domain now serves traffic and passes TLS ask.
	client.Get("http://custom.acme.example/login").AssertOK()
	client.WithIP("127.0.0.1").Get(platformURL + "/internal/tls/ask?domain=custom.acme.example").AssertOK()

	// Suspending the tenant causes TLS ask to deny the domain.
	if err := tenants.SetStatus(client.Context(), &tenant, models.TenantSuspended); err != nil {
		t.Fatalf("suspend tenant: %v", err)
	}
	client.WithIP("127.0.0.1").Get(platformURL + "/internal/tls/ask?domain=custom.acme.example").AssertNotFound()
}

func TestTenantSelfServiceCustomDomainsAndCNAMEVerification(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	platform := client.ActingAs(&admin)

	platform.PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code":           "beta",
		"name":           "Beta",
		"admin_name":     "Beta Admin",
		"admin_email":    "owner@beta.test",
		"admin_password": "BetaSecret1",
	}).AssertRedirect(platformURL + "/platform/tenants/1")

	tenant, err := model.Query[models.Tenant]().Where("code", "=", "beta").First(client.Context())
	if err != nil {
		t.Fatalf("load tenant: %v", err)
	}

	tenantURL := "http://beta.tenants.test"
	tenantClient := client.WithSession(map[string]any{})
	tenantClient.PostJSON(tenantURL+"/login", map[string]any{
		"email":    "owner@beta.test",
		"password": "BetaSecret1",
	}).AssertRedirect(tenantURL + "/admin/dashboard")

	// Free plan does not have custom_domains feature.
	tenantClient.Get(tenantURL + "/admin/domains").AssertForbidden()

	// Upgrade to pro plan (limit: 3 custom domains).
	if err := features.ChangePlan(client.Context(), &tenant, "pro"); err != nil {
		t.Fatalf("upgrade plan: %v", err)
	}

	tenantClient.Get(tenantURL + "/admin/domains").AssertOK().AssertInertia("domains/Index")

	// Add first domain.
	tenantClient.PostJSON(tenantURL+"/admin/domains", map[string]any{
		"host": "app.beta.example",
	}).AssertRedirect(tenantURL + "/admin/domains")

	domain, err := model.Query[models.TenantDomain]().Where("host", "=", "app.beta.example").First(client.Context())
	if err != nil {
		t.Fatalf("load domain: %v", err)
	}

	// Verify via CNAME pointing to beta.tenants.test.
	restore := tenants.StubDNS(
		func(_ context.Context, _ string) ([]string, error) {
			return nil, errors.New("no txt")
		},
		func(_ context.Context, host string) (string, error) {
			if host == "app.beta.example" {
				return "beta.tenants.test.", nil
			}
			return "", errors.New("no cname")
		},
	)
	defer restore()

	tenantClient.Post(fmt.Sprintf("%s/admin/domains/%d/verify", tenantURL, domain.ID), nil).
		AssertRedirect(tenantURL + "/admin/domains")

	domain, err = model.Query[models.TenantDomain]().Find(client.Context(), domain.ID)
	if err != nil || !domain.IsVerified() {
		t.Fatalf("expected domain to be verified, got status=%q err=%v", domain.Status, err)
	}

	// Set primary.
	tenantClient.Post(fmt.Sprintf("%s/admin/domains/%d/primary", tenantURL, domain.ID), nil).
		AssertRedirect(tenantURL + "/admin/domains")

	// Add 2 more to reach pro limit of 3, then 4th should fail validation.
	tenantClient.PostJSON(tenantURL+"/admin/domains", map[string]any{"host": "two.beta.example"}).AssertRedirect(tenantURL + "/admin/domains")
	tenantClient.PostJSON(tenantURL+"/admin/domains", map[string]any{"host": "three.beta.example"}).AssertRedirect(tenantURL + "/admin/domains")
	tenantClient.PostJSON(tenantURL+"/admin/domains", map[string]any{"host": "four.beta.example"}).AssertInvalid("host")

	// Delete one domain.
	tenantClient.Delete(fmt.Sprintf("%s/admin/domains/%d", tenantURL, domain.ID)).AssertRedirect(tenantURL + "/admin/domains")
	exists, err := model.Query[models.TenantDomain]().Where("id", "=", domain.ID).Exists(client.Context())
	if err != nil || exists {
		t.Fatalf("expected domain to be deleted, exists=%v err=%v", exists, err)
	}
}

func TestTLSAskEndpoint(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	platform := client.ActingAs(&admin)

	platform.PostJSON(platformURL+"/platform/tenants", map[string]any{
		"code":           "gamma",
		"name":           "Gamma",
		"admin_name":     "Gamma Admin",
		"admin_email":    "owner@gamma.test",
		"admin_password": "GammaSecret1",
	}).AssertRedirect(platformURL + "/platform/tenants/1")

	ask := client.WithIP("127.0.0.1")
	ask.Get(platformURL + "/internal/tls/ask").AssertStatus(400)
	ask.Get(platformURL + "/internal/tls/ask?domain=platform.test").AssertOK()
	ask.Get(platformURL + "/internal/tls/ask?domain=gamma.tenants.test").AssertOK()
	ask.Get(platformURL + "/internal/tls/ask?domain=unknown.tenants.test").AssertNotFound()
	ask.Get(platformURL + "/internal/tls/ask?domain=evil.example.com").AssertNotFound()
	client.WithIP("198.51.100.1").Get(platformURL + "/internal/tls/ask?domain=platform.test").AssertForbidden()
	// X-Forwarded-For must not override the TCP peer for this gate.
	client.WithIP("198.51.100.1").WithHeader("X-Forwarded-For", "127.0.0.1").
		Get(platformURL + "/internal/tls/ask?domain=platform.test").AssertForbidden()
}
