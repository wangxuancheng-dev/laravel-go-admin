package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/modules/media"
	"app/modules/settings"
)

func TestAdminCanUpdateSettings(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Get("/admin/settings").AssertOK().AssertInertia("admin/settings/Edit")
	client.ActingAs(&admin).Put("/admin/settings", url.Values{
		"site_name":        {"Acme Console"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"Asia/Shanghai"},
		"default_locale":   {"zh"},
	}).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": "site_name", "value": "Acme Console"})
	client.AssertDatabaseHas("settings", db.Values{"key": "default_locale", "value": "zh"})
	client.AssertDatabaseHas("settings", db.Values{"key": "support_email", "value": "help@acme.test"})

	client.ActingAs(&admin).Get("/admin/dashboard").
		AssertOK().
		AssertProp("name", "Acme Console").
		AssertProp("default_timezone", "Asia/Shanghai")
	client.Get("/login").AssertOK().AssertProp("name", "Acme Console")

	client.ActingAs(&admin).Put("/admin/settings", url.Values{
		"site_name":        {"Acme Console"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"Mars/Olympus"},
		"default_locale":   {"xx"},
	}).AssertInvalid("default_timezone", "default_locale")
}

func TestBrandColorTintsEveryPageFromTheFirstPaint(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	form := url.Values{
		"site_name":        {"Acme"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
	}

	client.ActingAs(&admin).Get("/admin/dashboard").AssertOK().AssertProp("brand_color", "").AssertDontSee("data-accent")

	form.Set("brand_color", "indigo")
	client.ActingAs(&admin).Put("/admin/settings", form).AssertRedirect("/admin/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": "brand_color", "value": "indigo"})

	client.ActingAs(&admin).Get("/admin/dashboard").AssertOK().
		AssertProp("brand_color", "indigo").
		AssertSee(`data-accent="indigo"`)
	client.Get("/login").AssertOK().AssertProp("brand_color", "indigo")

	form.Set("brand_color", "chartreuse")
	client.ActingAs(&admin).Put("/admin/settings", form).AssertInvalid("brand_color")

	form.Set("brand_color", "")
	client.ActingAs(&admin).Put("/admin/settings", form).AssertRedirect("/admin/settings")
	client.ActingAs(&admin).Get("/admin/dashboard").AssertOK().AssertProp("brand_color", "")
}

func TestSettingsSiteNameIsTrimmed(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/settings", url.Values{
		"site_name":        {"  Trimmed Co  "},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
	}).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": "site_name", "value": "Trimmed Co"})
	client.ActingAs(&admin).Get("/admin/dashboard").AssertOK().AssertProp("name", "Trimmed Co")

	client.ActingAs(&admin).Put("/admin/settings", url.Values{
		"site_name":        {"   "},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
	}).AssertInvalid("site_name")
}

func TestEditorCanViewButNotManageSettings(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")
	client.ActingAs(&editor).Get("/admin/settings").AssertOK()
	client.ActingAs(&editor).Put("/admin/settings", url.Values{
		"site_name":        {"Nope"},
		"support_email":    {"x@y.z"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
	}).AssertForbidden()
}

func TestAPISettingsRoundTrip(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	issued := client.PostJSON("/api/v1/tokens", map[string]string{
		"email": "admin@example.com", "password": "Admin123",
	}).AssertOK()
	api := client.WithToken(issued.JSON[struct {
		Token string `json:"token"`
	}]().Token)

	api.PutJSON("/api/v1/settings", map[string]string{
		"site_name": "API Site", "support_email": "api@example.com", "default_timezone": "UTC", "default_locale": "en",
	}).AssertOK()
	body := api.GetJSON("/api/v1/settings").AssertOK().JSON[map[string]string]()
	if body["site_name"] != "API Site" {
		t.Fatalf("got %#v", body)
	}

	api.PutJSON("/api/v1/settings", map[string]string{
		"site_name": "  Trimmed API  ", "support_email": "api@example.com", "default_timezone": "UTC", "default_locale": "en",
	}).AssertOK()
	client.AssertDatabaseHas("settings", db.Values{"key": "site_name", "value": "Trimmed API"})

	api.PutJSON("/api/v1/settings", map[string]string{
		"site_name": "   ", "support_email": "api@example.com", "default_timezone": "UTC", "default_locale": "en",
	}).AssertInvalid("site_name")
}

func TestPlatformConsoleKeepsAppName(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)

	owner := client.NewBrowser()
	owner.Post(acmeURL+"/login", url.Values{"email": {"owner@acme.test"}, "password": {"AcmeSecret1"}}).
		AssertRedirect(acmeURL + "/admin/dashboard")
	owner.Put(acmeURL+"/admin/settings", url.Values{
		"site_name":        {"Acme Brand"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
	}).AssertRedirect(acmeURL + "/admin/settings")

	owner.Get(acmeURL+"/admin/dashboard").AssertOK().AssertProp("name", "Acme Brand")
	owner.Get(acmeURL+"/login").AssertOK().AssertProp("name", "Acme Brand")

	client.ActingAs(&admin).Get(platformURL+"/platform/dashboard").
		AssertOK().
		AssertProp("name", "Laravel Go Admin").
		AssertProp("logo_url", "")
}

func TestEmptySiteNameFallsBackToAppName(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	if err := settings.Put(client.Context(), settings.KeySiteName, ""); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/admin/dashboard").
		AssertOK().
		AssertProp("name", "Laravel Go Admin")
}

func TestAdminCanSetAndClearWorkspaceLogo(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "logo.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().Where("name", "=", "logo.png").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	fileID := strconv.FormatInt(file.ID, 10)

	as.Put("/admin/settings", url.Values{
		"site_name":        {"Acme Console"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
		"logo_media_id":    {fileID},
	}).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": "logo_media_id", "value": fileID})
	client.AssertDatabaseHas("media_usages", db.Values{
		"media_file_id": file.ID, "usable_type": "workspace", "usable_id": 1,
	})

	dashURL := as.Get("/admin/dashboard").AssertOK().Prop[string]("logo_url")
	loginURL := client.Get("/login").AssertOK().Prop[string]("logo_url")
	if dashURL == "" || !strings.Contains(dashURL, "/storage/media/") {
		t.Fatalf("dashboard logo_url=%q", dashURL)
	}
	if loginURL != dashURL {
		t.Fatalf("login logo_url=%q, want %q", loginURL, dashURL)
	}

	as.Delete("/admin/media/"+fileID).
		AssertRedirect("/admin/media").
		AssertFlash("error", "This file is still in use and can't be moved to trash.")

	as.Put("/admin/settings", url.Values{
		"site_name":        {"Acme Console"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
	}).AssertRedirect("/admin/settings")

	client.AssertDatabaseHas("settings", db.Values{"key": "logo_media_id", "value": ""})
	client.AssertDatabaseMissing("media_usages", db.Values{"usable_type": "workspace", "usable_id": 1})
	as.Get("/admin/dashboard").AssertOK().AssertProp("logo_url", "")
}

func TestWorkspaceLogoMustBePublicImage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "notes.txt", Content: []byte("notes")}).
		AssertRedirect("/admin/media")
	text, err := model.Query[media.MediaFile]().Where("name", "=", "notes.txt").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/admin/settings", url.Values{
		"site_name":        {"Acme"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
		"logo_media_id":    {strconv.FormatInt(text.ID, 10)},
	}).AssertInvalid("logo_media_id")

	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{
		Field: "file", Name: "secret.png", Content: pngBytes,
	}).AssertRedirect("/admin/media")
	secret, err := model.Query[media.MediaFile]().Where("name", "=", "secret.png").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/admin/settings", url.Values{
		"site_name":        {"Acme"},
		"support_email":    {"help@acme.test"},
		"default_timezone": {"UTC"},
		"default_locale":   {"en"},
		"logo_media_id":    {strconv.FormatInt(secret.ID, 10)},
	}).AssertInvalid("logo_media_id")
}
