package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/internal/tenancy"
	"app/models"
)

func TestPlatformCanUpdateTenantPlanAndImpersonate(t *testing.T) {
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

	tenant := findTenant(t, client, "acme")
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	platform.PostJSON(path+"/impersonation", map[string]string{"email": "owner@acme.test"}).
		AssertRedirect(path)
	platform.Post(path+"/operations", url.Values{"kind": {models.OperationBackup}}).
		AssertRedirect(path)

	platform.Put(path+"/plan", url.Values{"plan": {"pro"}}).AssertRedirect(path)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "pro"})

	issued := platform.PostJSON(path+"/impersonation", map[string]string{"email": "owner@acme.test"}).
		AssertCreated()
	token := issued.JSON[struct {
		Token string `json:"token"`
		Email string `json:"email"`
	}]()
	if token.Token == "" || token.Email != "owner@acme.test" {
		t.Fatalf("unexpected impersonation response: %+v", token)
	}

	client.NewBrowser().WithToken(token.Token).
		GetJSON(acmeURL + "/api/v1/me").
		AssertOK().
		AssertJSON(map[string]any{"email": "owner@acme.test"})

	session := platform.PostJSON(path+"/impersonation", map[string]string{
		"email": "owner@acme.test",
		"mode":  "session",
	}).AssertCreated()
	link := session.JSON[struct {
		URL string `json:"url"`
	}]()
	if !strings.HasPrefix(link.URL, acmeURL+"/impersonate/") {
		t.Fatalf("session link %q should start with %s/impersonate/", link.URL, acmeURL)
	}
	client.NewBrowser().Get(link.URL).AssertRedirect(acmeURL + "/dashboard")
}
