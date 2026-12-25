package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
)

func TestRolesIndexFiltersBySearch(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).Get("/admin/roles?q=edit").AssertOK().AssertInertia("admin/roles/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("q", "edit")
		})
}

func TestAdministratorRoleCannotBeDeletedOrRenamed(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	role, err := model.Query[models.Role]().Where("slug", "=", models.AdminRole).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/roles/" + strconv.FormatInt(role.ID, 10)

	client.ActingAs(&admin).Delete(path).AssertForbidden()
	client.ActingAs(&admin).Put(path, url.Values{"name": {"Root"}, "slug": {"root"}}).AssertInvalid("slug")

	client.AssertDatabaseHas("roles", db.Values{"id": role.ID, "slug": models.AdminRole})
}

func TestRoleSlugMustBeUnique(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/roles", url.Values{"name": {"Editors"}, "slug": {"editor"}}).
		AssertInvalid("slug")
}

func TestSoftDeletedRoleSlugCanBeReused(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	editor, err := model.Query[models.Role]().Where("slug", "=", "editor").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Delete("/admin/roles/" + strconv.FormatInt(editor.ID, 10)).AssertRedirect("/admin/roles")
	client.ActingAs(&admin).Post("/admin/roles", url.Values{"name": {"Editor"}, "slug": {"editor"}}).
		AssertRedirect("/admin/roles")
	client.AssertDatabaseHas("roles", db.Values{"slug": "editor", "name": "Editor"})
}

func TestNewModulePermissionsAreGrantedOnlyOnce(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	editor, err := model.Query[models.Role]().With("permissions").Where("slug", "=", "editor").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Put("/admin/roles/"+strconv.FormatInt(editor.ID, 10), url.Values{
		"name": {"Editor"},
		"slug": {"editor"},
	}).AssertRedirect("/admin/roles")
	client.Seed("database")

	editor, err = model.Query[models.Role]().With("permissions").Find(client.Context(), editor.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(editor.Permissions) != 0 {
		t.Fatalf("re-seeding granted %d revoked permissions back to editor", len(editor.Permissions))
	}
}
