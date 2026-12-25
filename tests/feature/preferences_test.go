package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

func TestDisplayPreferencesFollowTheUserToAnotherBrowser(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.PutJSON("/admin/profile/preferences", map[string]any{
		"theme": "dark", "accent": "rose", "timezone": "Asia/Shanghai", "locale": "zh",
	}).AssertNoContent()
	client.AssertDatabaseHas("users", db.Values{
		"id": admin.ID, "theme": "dark", "accent": "rose", "timezone": "Asia/Shanghai", "locale": "zh",
	})

	other := client.NewBrowser().ActingAs(&admin).WithCookie("locale", "en")
	other.Get("/admin/dashboard").AssertOK().
		AssertProp("locale", "zh").
		AssertProp("accent", "rose").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Scope("user_preferences", func(prefs *webtest.JSON) {
				prefs.Equals("theme", "dark").Equals("accent", "rose").Equals("timezone", "Asia/Shanghai")
			})
		}).
		AssertSee(`data-accent="rose"`).
		AssertSee(`data-locale="zh"`)
}

func TestAccentFollowsTheWorkspaceUntilTheUserPicksOne(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/admin/settings", url.Values{
		"site_name": {"Acme"}, "default_timezone": {"UTC"}, "default_locale": {"en"}, "brand_color": {"indigo"},
	}).AssertRedirect("/admin/settings")

	as.Get("/admin/dashboard").AssertProp("accent", "indigo")

	as.PutJSON("/admin/profile/preferences", map[string]any{"accent": "neutral"}).AssertNoContent()
	as.Get("/admin/dashboard").AssertProp("accent", "").AssertProp("brand_color", "indigo").AssertDontSee("data-accent")

	as.PutJSON("/admin/profile/preferences", map[string]any{"accent": nil}).AssertNoContent()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "accent": nil})
	as.Get("/admin/dashboard").AssertProp("accent", "indigo")
}

func TestDisplayPreferencesRejectUnknownValues(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).PutJSON("/admin/profile/preferences", map[string]any{
		"theme": "sepia", "accent": "chartreuse", "timezone": "Mars/Olympus", "locale": "xx",
	}).AssertInvalid("theme", "accent", "timezone", "locale")
	client.PutJSON("/admin/profile/preferences", map[string]any{"theme": "dark"}).AssertUnauthorized()
}

func TestStaffSeeVisitorPagesAsVisitorsDo(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.PutJSON("/admin/profile/preferences", map[string]any{"accent": "rose", "locale": "zh"}).AssertNoContent()

	as.WithCookie("locale", "en").Get("/").AssertOK().
		AssertProp("locale", "en").AssertProp("accent", "").AssertPropMissing("currencies").
		AssertPropCount("menus", 0).AssertPropCount("auth.permissions", 0).AssertDontSee(admin.Email)
	as.Get("/admin/dashboard").AssertProp("locale", "zh").AssertProp("auth.user.email", admin.Email).
		AssertProp("currencies.0.code", "CNY")
}
