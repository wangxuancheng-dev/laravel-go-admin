package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/modules/settings"
)

func TestAdminCanUpdateSettings(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/settings").AssertOK().AssertInertia("admin/settings/Edit")
	client.ActingAs(&admin).Put("/settings", url.Values{
		"site_name":        {"Acme Console"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"Asia/Shanghai"},
	}).AssertRedirect("/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": "site_name", "value": "Acme Console"})
	client.AssertDatabaseHas("settings", db.Values{"key": "support_email", "value": "help@acme.test"})

	client.ActingAs(&admin).Get("/dashboard").
		AssertOK().
		AssertProp("name", "Acme Console")
	client.Get("/login").AssertOK().AssertProp("name", "Acme Console")
}

func TestSettingsSiteNameIsTrimmed(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/settings", url.Values{
		"site_name":        {"  Trimmed Co  "},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
	}).AssertRedirect("/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": "site_name", "value": "Trimmed Co"})
	client.ActingAs(&admin).Get("/dashboard").AssertOK().AssertProp("name", "Trimmed Co")

	client.ActingAs(&admin).Put("/settings", url.Values{
		"site_name":        {"   "},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
	}).AssertInvalid("site_name")
}

func TestEditorCanViewButNotManageSettings(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")
	client.ActingAs(&editor).Get("/settings").AssertOK()
	client.ActingAs(&editor).Put("/settings", url.Values{
		"site_name":        {"Nope"},
		"support_email":    {"x@y.z"},
		"default_timezone": {"UTC"},
	}).AssertForbidden()
}

func TestAPISettingsRoundTrip(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	api := client.WithToken(issued.JSON[struct {
		Token string `json:"token"`
	}]().Token)

	api.PutJSON("/api/v1/settings", map[string]string{
		"site_name": "API Site", "support_email": "api@example.com", "default_timezone": "UTC",
	}).AssertOK()
	body := api.GetJSON("/api/v1/settings").AssertOK().JSON[map[string]string]()
	if body["site_name"] != "API Site" {
		t.Fatalf("got %#v", body)
	}

	api.PutJSON("/api/v1/settings", map[string]string{
		"site_name": "  Trimmed API  ", "support_email": "api@example.com", "default_timezone": "UTC",
	}).AssertOK()
	client.AssertDatabaseHas("settings", db.Values{"key": "site_name", "value": "Trimmed API"})

	api.PutJSON("/api/v1/settings", map[string]string{
		"site_name": "   ", "support_email": "api@example.com", "default_timezone": "UTC",
	}).AssertInvalid("site_name")
}

func TestPlatformConsoleKeepsAppName(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)

	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/dashboard")
	owner.Put(acmeURL+"/settings", url.Values{
		"site_name":        {"Acme Brand"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
	}).AssertRedirect(acmeURL + "/settings")

	owner.Get(acmeURL+"/dashboard").AssertOK().AssertProp("name", "Acme Brand")
	owner.Get(acmeURL+"/login").AssertOK().AssertProp("name", "Acme Brand")

	client.ActingAs(&admin).Get(platformURL+"/platform/dashboard").
		AssertOK().
		AssertProp("name", "Laravel Go Admin")
}

func TestEmptySiteNameFallsBackToAppName(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	if err := settings.Put(client.Context(), settings.KeySiteName, ""); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/dashboard").
		AssertOK().
		AssertProp("name", "Laravel Go Admin")
}
