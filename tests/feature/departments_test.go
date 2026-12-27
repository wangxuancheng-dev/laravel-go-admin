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
	"app/modules/tasks"
)

func TestAdminBuildsADepartmentTree(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Post("/admin/departments", url.Values{"name": {"Ops"}}).AssertOK()
	ops, err := model.Query[models.Department]().Where("name", "=", "Ops").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	opsID := strconv.FormatInt(ops.ID, 10)
	as.Post("/admin/departments", url.Values{"name": {"Night shift"}, "parent_id": {opsID}}).AssertOK()
	night, err := model.Query[models.Department]().Where("name", "=", "Night shift").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if night.Path != ops.Path+strconv.FormatInt(night.ID, 10)+"/" {
		t.Fatalf("child path = %q under %q", night.Path, ops.Path)
	}

	as.PutJSON("/admin/departments/"+opsID, map[string]any{"name": "Ops", "parent_id": night.ID}).AssertInvalid("parent_id")

	as.Delete("/admin/departments/"+opsID).AssertFlash("error", "Move its sub-departments and users elsewhere before deleting it.")
	client.AssertDatabaseHas("departments", db.Values{"id": ops.ID})

	as.Get("/admin/departments").AssertOK().AssertInertia("admin/departments/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("departments", 5) // the demo tree's three, plus two
		})
}

func TestMovingADepartmentMovesItsSubtree(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	a := department(t, client, "A", nil)
	b := department(t, client, "B", nil)
	child := department(t, client, "A child", &a.ID)
	grandchild := department(t, client, "A grandchild", &child.ID)

	client.ActingAs(&admin).PutJSON("/admin/departments/"+strconv.FormatInt(child.ID, 10), map[string]any{
		"name": "Moved", "parent_id": b.ID,
	}).AssertOK()

	moved, err := model.Find[models.Department](ctx, grandchild.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := b.Path + strconv.FormatInt(child.ID, 10) + "/" + strconv.FormatInt(grandchild.ID, 10) + "/"
	if moved.Path != want {
		t.Fatalf("grandchild path = %q, want %q", moved.Path, want)
	}
}

func TestDataScopesLimitWhichUsersAndTasksAreSeen(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	head := department(t, client, "HQ", nil)
	team := department(t, client, "Team", &head.ID)
	other := department(t, client, "Other", nil)

	inTeam := memberOf(t, client, "team@example.com", team.ID)
	inOther := memberOf(t, client, "other@example.com", other.ID)
	teamTask := taskFor(t, client, inTeam, "Team task")
	otherTask := taskFor(t, client, inOther, "Other task")

	slugs := []string{"users.view", "users.manage", "tasks.view", "tasks.update", "tasks.manage"}
	cases := []struct {
		scope string
		users int
		tasks int
	}{
		// Each case adds its manager to HQ, so later cases see earlier managers.
		{models.DataScopeAll, 5, 3},            // admin, demo, two members, itself; the demo task too
		{models.DataScopeDepartmentTree, 3, 1}, // two managers in HQ, the Team member
		{models.DataScopeDepartment, 3, 0},     // three managers in HQ
		{models.DataScopeSelf, 1, 0},
	}
	for _, c := range cases {
		manager := scopedUser(t, client, c.scope+"@example.com", c.scope, &head.ID, slugs...)
		as := client.ActingAs(&manager)

		as.Get("/admin/users").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("users.data", c.users)
		})
		as.Get("/admin/tasks").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("tasks.data", c.tasks)
		})

		otherEdit := "/admin/tasks/" + strconv.FormatInt(otherTask.ID, 10) + "/edit"
		teamEdit := "/admin/tasks/" + strconv.FormatInt(teamTask.ID, 10) + "/edit"
		if c.scope == models.DataScopeAll {
			as.Get(otherEdit).AssertOK()
		} else {
			as.Get(otherEdit).AssertNotFound()
			as.Get("/admin/users/" + strconv.FormatInt(inOther.ID, 10) + "/edit").AssertNotFound()
		}
		if c.tasks == 1 {
			as.Get(teamEdit).AssertOK()
		}
	}
}

func TestScopedManagerCannotWidenTheirReach(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	head := department(t, client, "HQ", nil)
	other := department(t, client, "Other", nil)
	manager := scopedUser(t, client, "lead@example.com", models.DataScopeDepartmentTree, &head.ID,
		"users.view", "users.manage", "roles.view", "roles.manage")
	as := client.ActingAs(&manager)

	as.Post("/admin/roles", url.Values{"name": {"Everyone"}, "slug": {"everyone"}, "data_scope": {models.DataScopeAll}}).
		AssertInvalid("data_scope")
	as.Post("/admin/roles", url.Values{"name": {"Team"}, "slug": {"team"}, "data_scope": {models.DataScopeDepartment}}).
		AssertRedirect("/admin/roles")

	newUser := url.Values{"name": {"New"}, "email": {"new@example.com"}, "password": {"Password123!x"}}
	as.Post("/admin/users", newUser).AssertInvalid("department_id")
	newUser.Set("department_id", strconv.FormatInt(other.ID, 10))
	as.Post("/admin/users", newUser).AssertInvalid("department_id")
	newUser.Set("department_id", strconv.FormatInt(head.ID, 10))
	as.Post("/admin/users", newUser).AssertRedirect("/admin/users")
	client.AssertDatabaseHas("users", db.Values{"email": "new@example.com", "department_id": head.ID})

	admin, err := model.Query[models.User]().Where("email", "=", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Get("/admin/users/" + strconv.FormatInt(admin.ID, 10) + "/edit").AssertNotFound()
}

func TestScopedUsersSeeOnlyTheirTasksThroughTheAPI(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	team := department(t, client, "Team", nil)
	mine := scopedUser(t, client, "me@example.com", models.DataScopeSelf, &team.ID, "tasks.view")
	colleague := memberOf(t, client, "colleague@example.com", team.ID)
	taskFor(t, client, mine, "Mine")
	theirs := taskFor(t, client, colleague, "Theirs")

	api := apiToken(t, client, "me@example.com", "Password123")
	api.Get("/api/v1/tasks").AssertOK().AssertJSONMatches(func(body *webtest.JSON) {
		body.Count("data", 1).First("data", func(row *webtest.JSON) {
			row.Equals("title", "Mine").Etc()
		}).Etc()
	})
	api.Get("/api/v1/tasks/" + strconv.FormatInt(theirs.ID, 10)).AssertNotFound()
}

func department(t *testing.T, client *laraveltest.Client, name string, parentID *int64) models.Department {
	t.Helper()
	d, err := actions.CreateDepartment(client.Context(), actions.DepartmentInput{Name: name, ParentID: parentID})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// scopedUser is userWith whose role has the given data scope, in departmentID.
func scopedUser(t *testing.T, client *laraveltest.Client, email, scope string, departmentID *int64, slugs ...string) models.User {
	t.Helper()
	ctx := client.Context()
	user := userWith(t, client, email, slugs...)
	if _, err := model.Query[models.Role]().WhereRelationEq("users", "id", user.ID).Update(ctx, db.Values{"data_scope": scope}); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &user, db.Values{"department_id": departmentID}); err != nil {
		t.Fatal(err)
	}
	return user
}

func memberOf(t *testing.T, client *laraveltest.Client, email string, departmentID int64) models.User {
	t.Helper()
	return scopedUser(t, client, email, models.DataScopeSelf, &departmentID)
}

func taskFor(t *testing.T, client *laraveltest.Client, user models.User, title string) tasks.Task {
	t.Helper()
	task := tasks.Task{UserID: &user.ID, Title: title, Status: "open"}
	if err := model.Create(client.Context(), &task); err != nil {
		t.Fatal(err)
	}
	return task
}

func TestOnlyManagersWhoSeeSubDepartmentsMayAddThem(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	head := department(t, client, "HQ", nil)
	headID := strconv.FormatInt(head.ID, 10)

	own := scopedUser(t, client, "own@example.com", models.DataScopeDepartment, &head.ID, "departments.view", "departments.manage")
	client.ActingAs(&own).Post("/admin/departments", url.Values{"name": {"Hidden"}, "parent_id": {headID}}).AssertInvalid("parent_id")

	tree := scopedUser(t, client, "tree@example.com", models.DataScopeDepartmentTree, &head.ID, "dashboard.view", "departments.view", "departments.manage")
	client.ActingAs(&tree).Post("/admin/departments", url.Values{"name": {"Visible"}, "parent_id": {headID}}).AssertOK()
	client.AssertDatabaseHas("departments", db.Values{"name": "Visible", "parent_id": head.ID})
}
