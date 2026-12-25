package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions/tenants"
	"app/internal/tenancy"
	"app/models"
)

// acmeDomain gives tenant a verified domain set aside for purpose.
func acmeDomain(t *testing.T, client *laraveltest.Client, tenant models.Tenant, host, purpose string) models.TenantDomain {
	t.Helper()
	domain := models.TenantDomain{TenantID: tenant.ID, Host: host, Status: models.DomainVerified}
	if err := model.Create(client.Context(), &domain); err != nil {
		t.Fatal(err)
	}
	if err := tenants.SetDomainPurpose(client.Context(), tenant, &domain, purpose); err != nil {
		t.Fatal(err)
	}
	return domain
}

func TestATenantsDomainsSplitItsConsoleFromItsVisitors(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	guest := client.NewBrowser()
	guest.Get(acmeURL + "/login").AssertOK()
	guest.Get(acmeURL + "/").AssertInertia("public/Home")

	console := acmeDomain(t, client, tenant, "admin.acme.example", models.DomainConsole)
	acmeDomain(t, client, tenant, "staff.acme.example", models.DomainConsole)
	// The subdomain leaves the console to the domains set aside for it.
	guest.Get(acmeURL + "/login").AssertNotFound()
	guest.Get(acmeURL + "/admin").AssertNotFound()
	guest.Get(acmeURL + "/").AssertInertia("public/Home")

	acmeDomain(t, client, tenant, "www.acme.example", models.DomainPublic)
	guest.Get(acmeURL + "/").AssertNotFound()

	for _, host := range []string{"http://admin.acme.example", "http://staff.acme.example"} {
		guest.Get(host + "/").AssertRedirect(host + "/login")
		guest.Get(host + "/login").AssertOK()
		guest.Get(host + "/members/login").AssertNotFound()
	}
	www := "http://www.acme.example"
	guest.Get(www + "/").AssertInertia("public/Home")
	guest.Get(www + "/members/login").AssertOK()
	for _, path := range []string{"/login", "/admin", "/admin/dashboard", "/api/v1/openapi.json"} {
		guest.Get(www + path).AssertNotFound()
	}

	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if got := tenancy.ConsoleURL(ctx, "/users"); got != "http://admin.acme.example/admin/users" {
		t.Errorf("ConsoleURL = %s", got)
	}
	if got := tenancy.ConsoleURL(ctx, "/users?q=new%40acme.test"); got != "http://admin.acme.example/admin/users?q=new%40acme.test" {
		t.Errorf("ConsoleURL with a query = %s", got)
	}
	if got := tenancy.VisitorURL(ctx, "/support"); got != "http://www.acme.example/support" {
		t.Errorf("VisitorURL = %s", got)
	}
	if got := tenancy.TenantURL(client.Context(), tenant, "/register"); got != "http://admin.acme.example/register" {
		t.Errorf("TenantURL = %s", got)
	}

	// Editing the tenant's profile keeps what its domains serve.
	if err := tenants.UpdateProfile(client.Context(), &tenant, tenants.Profile{
		Name: "Acme", Domains: []string{"admin.acme.example", "www.acme.example"},
	}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("tenant_domains", db.Values{"host": "www.acme.example", "purpose": models.DomainPublic})

	// Without its console domain, the subdomain opens the console again.
	console, err = model.Query[models.TenantDomain]().Where("host", "=", "admin.acme.example").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := tenants.DeleteDomain(client.Context(), tenant, &console); err != nil {
		t.Fatal(err)
	}
	guest.Get(acmeURL + "/login").AssertOK()
}

func TestStaffCannotCloseTheConsoleTheyAreOn(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	domain := acmeDomain(t, client, tenant, "admin.acme.example", "")
	path := "/admin/domains/" + strconv.FormatInt(domain.ID, 10)
	console := url.Values{"purpose": {models.DomainConsole}}

	acmeOwner(t, client).Put(acmeURL+path, console).AssertInvalid("purpose")

	there := client.NewBrowser()
	there.Post("http://admin.acme.example/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}})
	there.Put("http://admin.acme.example"+path, url.Values{"purpose": {models.DomainPublic}}).AssertInvalid("purpose")
	there.Put("http://admin.acme.example"+path, url.Values{"purpose": {"other"}}).AssertInvalid("purpose")
	there.Put("http://admin.acme.example"+path, console).AssertRedirect("http://admin.acme.example/admin/domains")
	client.NewBrowser().Get(acmeURL + "/login").AssertNotFound()

	// The platform's operators can always undo it.
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	client.ActingAs(&admin).Put(tenantPath+"/domains/"+strconv.FormatInt(domain.ID, 10), url.Values{"purpose": {""}}).
		AssertRedirect(tenantPath)
	client.NewBrowser().Get(acmeURL + "/login").AssertOK()

	pending, err := tenants.AddDomain(client.Context(), tenant, "new.acme.example")
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Put(tenantPath+"/domains/"+strconv.FormatInt(pending.ID, 10), console).AssertInvalid("purpose")
}

func TestThePlatformAnswersOnEachOfItsHosts(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, laraveltest.Env(map[string]string{
		"PLATFORM_HOST": "platform.test, ops.example.com",
	}))
	client.Get(platformURL + "/login").AssertOK()
	client.Get("http://ops.example.com/login").AssertOK()
	client.Get("http://other.example.com/login").AssertNotFound()
}

func TestOneWorkspaceSplitsItsHostsByEnvironment(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"CONSOLE_HOSTS": "admin.shop.test,staff.shop.test",
		"PUBLIC_HOSTS":  "www.shop.test",
	}))
	for _, host := range []string{"http://admin.shop.test", "http://staff.shop.test"} {
		client.Get(host + "/login").AssertOK()
		client.Get(host + "/").AssertRedirect(host + "/login")
		client.Get(host + "/members/login").AssertNotFound()
	}
	client.Get("http://www.shop.test/").AssertInertia("public/Home")
	client.Get("http://www.shop.test/members/login").AssertOK()
	client.ActingAs(&admin).Get("http://www.shop.test/admin/dashboard").AssertNotFound()
	client.Get("http://www.shop.test/login").AssertNotFound()
	client.Get("http://other.shop.test/").AssertNotFound()
	client.Get("http://other.shop.test/login").AssertNotFound()

	if got := tenancy.ConsoleURL(client.Context(), "/users"); got != "http://admin.shop.test/admin/users" {
		t.Errorf("ConsoleURL = %s", got)
	}
	// The console's own links to visitors' pages lead to the visitors' domain.
	client.ActingAs(&admin).Get("http://staff.shop.test/admin/wallet").AssertProp("pay_url", "http://www.shop.test/pay")
	if got := tenancy.HostURL(client.Context(), "/support"); got != "http://www.shop.test/support" {
		t.Errorf("HostURL = %s", got)
	}
}

func TestHostsNamedInTheEnvironmentAreTrusted(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"CONSOLE_HOSTS": "admin.shop.test",
		// The host check doesn't run in local or testing.
		"APP_ENV": "staging",
	}))
	client.Get("http://admin.shop.test/login").AssertOK()
	client.Get("http://other.shop.test/login").AssertStatus(400)
}
