package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// manager holds users.* and roles.* but nothing else, as a delegated helper would.
func manager(t *testing.T) (*laraveltest.Client, models.User, models.User) {
	t.Helper()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()

	permissions, err := model.Query[models.Permission]().
		WhereIn("slug", []string{"users.view", "users.manage", "roles.view", "roles.manage"}).
		Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, p := range permissions {
		ids = append(ids, p.ID)
	}
	role, err := actions.CreateRole(ctx, actions.RoleInput{Name: "Manager", Slug: "manager", PermissionIDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(ctx, actions.UserInput{
		Name: "Manager", Email: "manager@example.com", Password: "Password123", RoleIDs: []int64{role.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	return client, admin, user
}

func roleID(t *testing.T, client *laraveltest.Client, slug string) string {
	t.Helper()
	role, err := model.Query[models.Role]().Where("slug", "=", slug).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return strconv.FormatInt(role.ID, 10)
}

func TestNonAdminCannotGrantTheAdminRole(t *testing.T) {
	t.Parallel()
	client, _, user := manager(t)
	as := client.ActingAs(&user)

	as.Post("/admin/users", url.Values{
		"name": {"Sneaky"}, "email": {"sneaky@example.com"}, "password": {"Password123"},
		"role_ids[]": {roleID(t, client, "admin")},
	}).AssertInvalid("role_ids")

	as.Put("/admin/users/"+strconv.FormatInt(user.ID, 10), url.Values{
		"name": {"Manager"}, "email": {"manager@example.com"},
		"role_ids[]": {roleID(t, client, "manager"), roleID(t, client, "admin")},
	}).AssertInvalid("role_ids")
}

func TestNonAdminCannotGrantARoleWithPermissionsTheyLack(t *testing.T) {
	t.Parallel()
	client, _, user := manager(t)

	client.ActingAs(&user).Post("/admin/users", url.Values{
		"name": {"Writer"}, "email": {"writer@example.com"}, "password": {"Password123"},
		"role_ids[]": {roleID(t, client, "editor")},
	}).AssertInvalid("role_ids")
}

func TestNonAdminCannotTouchAnAdministrator(t *testing.T) {
	t.Parallel()
	client, admin, user := manager(t)
	as := client.ActingAs(&user)
	path := "/admin/users/" + strconv.FormatInt(admin.ID, 10)

	as.Get(path + "/edit").AssertForbidden()
	as.Put(path, url.Values{"name": {"Admin"}, "email": {"admin@example.com"}, "password": {"TakenOver1"}}).
		AssertForbidden()
	as.Delete(path).AssertForbidden()
}

func TestUsersManageCannotTakeOverAMorePrivilegedUser(t *testing.T) {
	t.Parallel()
	client, _, managerUser := manager(t)
	ctx := client.Context()
	security, err := model.Query[models.Permission]().Where("slug", "=", "security.manage").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	role, err := actions.CreateRole(ctx, actions.RoleInput{
		Name: "SecOps", Slug: "secops", PermissionIDs: []int64{security.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	target, err := actions.CreateUser(ctx, actions.UserInput{
		Name: "SecOps", Email: "secops@example.com", Password: "Password123", RoleIDs: []int64{role.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(target.ID, 10)
	as := client.ActingAs(&managerUser)
	as.Get(path + "/edit").AssertForbidden()
	as.Put(path, url.Values{"name": {"SecOps"}, "email": {"secops@example.com"}, "password": {"TakenOver1"}}).
		AssertForbidden()
	as.Post(path+"/sessions/revoke", url.Values{}).AssertForbidden()
	as.Delete(path + "/two-factor").AssertForbidden()
}

func TestNonAdminCanOnlyGrantPermissionsTheyHold(t *testing.T) {
	t.Parallel()
	client, _, user := manager(t)
	as := client.ActingAs(&user)
	articles, err := model.Query[models.Permission]().Where("slug", "=", "articles.delete").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	users, err := model.Query[models.Permission]().Where("slug", "=", "users.view").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	as.Post("/admin/roles", url.Values{
		"name": {"Cleaner"}, "slug": {"cleaner"}, "permission_ids[]": {strconv.FormatInt(articles.ID, 10)},
	}).AssertInvalid("permission_ids")
	as.Post("/admin/roles", url.Values{
		"name": {"Auditor"}, "slug": {"auditor"}, "permission_ids[]": {strconv.FormatInt(users.ID, 10)},
	}).AssertRedirect("/admin/roles")

	as.Get("/admin/roles/" + roleID(t, client, "editor") + "/edit").AssertForbidden()
	as.Get("/admin/roles/" + roleID(t, client, "admin") + "/edit").AssertForbidden()
}

func TestAdminCannotDropTheirOwnAdminRole(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Put("/admin/users/"+strconv.FormatInt(admin.ID, 10), url.Values{
		"name": {"Admin"}, "email": {"admin@example.com"}, "role_ids[]": {roleID(t, client, "editor")},
	}).AssertInvalid("role_ids")
}
