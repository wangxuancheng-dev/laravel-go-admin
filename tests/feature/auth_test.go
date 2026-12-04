package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/factory"
	"go.laravel.com/hash"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestGuestIsRedirectedFromDashboard(t *testing.T) {
	client := tests.New(t)
	client.Get("/dashboard").AssertRedirect("/login")
}

func TestUserCanLogInAndOut(t *testing.T) {
	client := tests.New(t)
	hashed, err := hash.Make(client.Context(), "Secret123")
	if err != nil {
		t.Fatal(err)
	}
	user := client.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.Email = "login@example.com"
		u.Password = hashed
	}))

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"Secret123"},
	}).AssertRedirect("/dashboard").AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}

func TestPermissionMiddlewareDeniesArticlesWithoutPermission(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.ActingAs(&user).Get("/articles").AssertForbidden()
}

func TestMenusOnlyListPagesTheUserMayOpen(t *testing.T) {
	client, editor := seeded(t, "demo@example.com")

	client.ActingAs(&editor).Get("/dashboard").
		AssertOK().
		AssertInertia("admin/Dashboard").
		AssertProp("menus.0.href", "/dashboard").
		AssertProp("menus.1.href", "/articles").
		AssertProp("menus.1.section", "Content").
		AssertProp("menus.2.href", "/tasks").
		AssertProp("menus.3.href", "/media").
		AssertProp("menus.4.href", "/dictionaries").
		AssertProp("menus.4.section", "Configuration").
		AssertProp("menus.5.href", "/settings").
		AssertProp("menus.6.href", "/billing").
		AssertProp("menus.6.section", "Billing").
		AssertProp("menus.7.href", "/billing/plan").
		AssertProp("menus.8.href", "/notifications").
		AssertProp("menus.8.account", true).
		AssertProp("menus.9.href", "/profile").
		AssertProp("menus.9.account", true).
		AssertPropMissing("menus.10")
}
