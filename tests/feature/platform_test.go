package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/models"
	"app/tests"
)

func TestEachConsoleListsItsDashboardFirst(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")

	for home, as := range map[string]*laraveltest.Client{
		platformURL + "/platform/dashboard": client.ActingAs(&admin),
		acmeURL + "/dashboard":              owner,
	} {
		as.Get(home).AssertInertiaMatches(func(props *webtest.JSON) {
			props.First("menus", func(menu *webtest.JSON) { menu.Equals("title", "Dashboard").Etc() })
		})
	}
}

func TestCreateAdminCommandMakesAPlatformOperator(t *testing.T) {
	client := tests.New(t, tenancyOn)

	client.Command("admin:create --name Ops --email Ops@Example.com --password OpsSecret1").
		AssertSuccessful().
		AssertErrorOutputContains("platform console")
	client.Command("admin:create --name Ops --email ops@example.com --password OpsSecret1").AssertFailed()

	browser := client.NewBrowser()
	browser.Post(platformURL+"/login", url.Values{"email": {"ops@example.com"}, "password": {"OpsSecret1"}}).
		AssertRedirect(platformURL + "/platform/dashboard")
	browser.Get(platformURL + "/platform/users").AssertOK().AssertInertia("admin/users/Index")
}

func TestOperatorsAreManagedInThePlatformConsole(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.ActingAs(&admin).Post(platformURL+"/platform/users", url.Values{
		"name":     {"Second operator"},
		"email":    {"second@example.com"},
		"password": {"Password123"},
	}).AssertRedirect("/platform/users")

	client.AssertDatabaseHas("users", db.Values{"email": "second@example.com"})
}

func TestPlatformTenantsIndexFilters(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ready := models.Tenant{Code: "readyco", Name: "Ready Co", Status: models.TenantReady, Plan: "pro", DatabaseURL: "unused"}
	pending := models.Tenant{Code: "pendco", Name: "Pending Co", Status: models.TenantPending, Plan: "free", DatabaseURL: "unused"}
	if err := model.Create(client.Context(), &ready); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &pending); err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&admin)
	as.Get(platformURL + "/platform/tenants?q=ready&status=ready&plan=pro").
		AssertOK().
		AssertInertia("platform/tenants/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "ready")
			props.Equals("status", "ready")
			props.Equals("plan", "pro")
			props.Equals("tenants.total", 1)
		})
}

func TestPlatformTenantInvitesListAndRevoke(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	as := client.ActingAs(&admin)

	as.Post(path+"/invites", url.Values{}).AssertRedirect(path)
	client.AssertDatabaseCount("tenant_invites", 1)

	as.Get(path).AssertOK().AssertInertia("platform/tenants/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Has("invites")
		})

	invite, err := model.Query[models.TenantInvite]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Delete(path + "/invites/" + strconv.FormatInt(invite.ID, 10)).AssertRedirect(path)
	client.AssertDatabaseMissing("tenant_invites", db.Values{"id": invite.ID})
}

func TestPlatformTenantProfileUpdate(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)

	client.ActingAs(&admin).Put(path, url.Values{
		"name":      {"Acme Renamed"},
		"domains[]": {"acme.example.org"},
	}).AssertRedirect(path)
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "name": "Acme Renamed"})
	client.AssertDatabaseHas("tenant_domains", db.Values{"tenant_id": tenant.ID, "host": "acme.example.org"})
}

func TestPlatformDashboardListsOps(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	tenant := models.Tenant{Code: "opsco", Name: "Ops Co", Status: models.TenantReady, DatabaseURL: "unused"}
	if err := model.Create(client.Context(), &tenant); err != nil {
		t.Fatal(err)
	}
	msg := "disk full"
	failed := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationBackup,
		Status: models.OperationFailed, Message: &msg,
	}
	active := models.TenantOperation{
		TenantID: tenant.ID, TenantCode: tenant.Code, Kind: models.OperationMigrate,
		Status: models.OperationQueued,
	}
	if err := model.Create(client.Context(), &failed); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &active); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/dashboard").
		AssertOK().
		AssertInertia("platform/Dashboard").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Has("active_ops")
			props.Has("failed_ops")
		})
}

func TestPlatformViewerCanOnlyLook(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	viewer, err := model.Query[models.Role]().Where("slug", "=", "viewer").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(client.Context(), actions.UserInput{
		Name: "Viewer", Email: "viewer@example.com", Password: "Password123", RoleIDs: []int64{viewer.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	tenant := models.Tenant{Code: "acme", Name: "Acme", Status: models.TenantReady, DatabaseURL: "unused"}
	if err := model.Create(client.Context(), &tenant); err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&user)
	tenantPath := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	as.Get(platformURL + "/platform/tenants").AssertOK()
	as.Post(tenantPath+"/operations", url.Values{"kind": {models.OperationBackup}}).AssertForbidden()
	as.Post(tenantPath+"/suspension", nil).AssertForbidden()
	as.Get(platformURL + "/platform/users").AssertForbidden()
}
