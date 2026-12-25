package tests

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/actions/tenants"
	"app/internal/features"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
)

// Shared by tests/feature and the feature tests that plugin modules keep
// beside their code (docs/plugins.md).

const (
	PlatformURL = "http://platform.test"
	AcmeURL     = "http://acme.tenants.test"
)

// TenancyOn turns on tenancy with the platform at PlatformURL and tenants
// under tenants.test.
var TenancyOn = laraveltest.Env(map[string]string{
	"TENANCY_ENABLED":     "true",
	"PLATFORM_HOST":       "platform.test",
	"TENANCY_BASE_DOMAIN": "tenants.test",
	"APP_URL":             "http://platform.test",
})

// TenantStorage keeps tenant databases in a temporary directory.
func TenantStorage(t *testing.T) laraveltest.Option {
	return laraveltest.Env(map[string]string{"TENANCY_STORAGE": t.TempDir()})
}

// Seeded returns a client with the demo data seeded and the user with the given email.
func Seeded(t *testing.T, email string, with ...laraveltest.Option) (*laraveltest.Client, models.User) {
	t.Helper()
	client := New(t, with...)
	features.Invalidate(client.Context())
	quota.Invalidate(client.Context())
	client.Seed("database")

	user, err := model.Query[models.User]().Where("email", "=", email).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return client, user
}

// UserWith creates a user whose only role grants the given permission slugs.
func UserWith(t *testing.T, client *laraveltest.Client, email string, slugs ...string) models.User {
	t.Helper()
	ctx := client.Context()
	permissions, err := model.Query[models.Permission]().WhereIn("slug", slugs).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, p := range permissions {
		ids = append(ids, p.ID)
	}
	slug := strings.NewReplacer("@", "-", ".", "-").Replace(email)
	role, err := actions.CreateRole(ctx, actions.RoleInput{Name: email, Slug: slug, PermissionIDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(ctx, actions.UserInput{
		Name: email, Email: email, Password: "Password123", RoleIDs: []int64{role.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// ProvisionAcme creates the acme tenant on the pro plan, with owner@acme.test
// as its administrator.
func ProvisionAcme(t *testing.T, client *laraveltest.Client) models.Tenant {
	t.Helper()
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	tenant, err := tenants.Create(client.Context(), tenants.Input{
		Code:  "acme",
		Name:  "Acme",
		Admin: actions.UserInput{Name: "Owner", Email: "owner@acme.test", Password: "AcmeSecret1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(client.Context(), &tenant, db.Values{"plan": "pro"}); err != nil {
		t.Fatal(err)
	}
	tenant.Plan = "pro"
	return tenant
}

// AcmeOwner signs in as acme's administrator.
func AcmeOwner(t *testing.T, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()
	acme := client.NewBrowser()
	acme.Post(AcmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(AcmeURL + "/admin/dashboard")
	return acme
}

// OnPlan moves tenant to plan.
func OnPlan(t *testing.T, client *laraveltest.Client, tenant *models.Tenant, plan string) {
	t.Helper()
	if err := features.SetPlan(client.Context(), tenant, plan, nil, nil); err != nil {
		t.Fatal(err)
	}
}

// FindSection returns the props of module's section on an Inertia page
// (module.Sections), and whether the page has it.
func FindSection(page *webtest.Response, module string) (map[string]any, bool) {
	for _, section := range page.Prop[[]struct {
		Module string         `json:"module"`
		Props  map[string]any `json:"props"`
	}]("sections") {
		if section.Module == module {
			return section.Props, true
		}
	}
	return nil, false
}

// Section is FindSection for a section the page must have.
func Section(t *testing.T, page *webtest.Response, module string) map[string]any {
	t.Helper()
	props, ok := FindSection(page, module)
	if !ok {
		t.Fatalf("the page has no %s section", module)
	}
	return props
}
