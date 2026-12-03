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
