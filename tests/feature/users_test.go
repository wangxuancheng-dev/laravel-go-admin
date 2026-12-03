package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

func TestAdminCanCreateUserWithRole(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	editor, err := model.Query[models.Role]().Where("slug", "=", "editor").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Post("/users", url.Values{
		"name":       {"Jane"},
		"email":      {"Jane@Example.com"},
		"password":   {"Password123"},
		"role_ids[]": {strconv.FormatInt(editor.ID, 10)},
	}).AssertRedirect("/users")

	client.AssertDatabaseHas("users", db.Values{"email": "jane@example.com"})
}

func TestUserPasswordMustBeStrong(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/users", url.Values{
		"name":     {"Weak"},
		"email":    {"weak@example.com"},
		"password": {"password123"},
	}).AssertInvalid("password")
}

func TestUserEmailMustBeUnique(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/users", url.Values{
		"name":     {"Copy"},
		"email":    {"demo@example.com"},
		"password": {"Password123"},
	}).AssertInvalid("email")
}

func TestUpdatingUserWithoutPasswordKeepsIt(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	demo, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Put("/users/"+strconv.FormatInt(demo.ID, 10), url.Values{
		"name":  {"Renamed"},
		"email": {"demo@example.com"},
	}).AssertRedirect("/users")

	demo, err = model.Query[models.User]().Find(client.Context(), demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	if demo.Name != "Renamed" {
		t.Fatalf("name = %q, want Renamed", demo.Name)
	}
	if !hash.Check("Demo1234", demo.Password) {
		t.Fatal("password changed although none was submitted")
	}
}

func TestUserCannotDeleteThemselves(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Delete("/users/" + strconv.FormatInt(admin.ID, 10)).AssertForbidden()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID})
}
