package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
)

func TestUserEditPageShowsWhatWasDoneToTheUser(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	target := models.User{Name: "Bea", Email: "bea@example.com", Password: "unused"}
	if err := model.Create(client.Context(), &target); err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(target.ID, 10)

	as.Put(path, url.Values{"name": {""}, "email": {"bea@example.com"}}).AssertInvalid("name")
	as.Put(path, url.Values{"name": {"Bea Two"}, "email": {"bea@example.com"}}).AssertRedirect("/admin/users")
	as.Post(path+"/disable", nil).AssertRedirectContains("/admin/users")

	as.Get(path + "/edit").AssertOK().
		AssertDeferred("history").
		LoadDeferredProps().
		AssertInertiaMatches(func(props *webtest.JSON) {
			// Newest first; the form that failed validation changed nothing.
			props.Count("history", 2)
			props.Equals("history.0.method", "POST")
			props.Equals("history.0.action", "/disable")
			props.Equals("history.0.actor.email", admin.Email)
			props.Equals("history.1.method", "PUT")
			props.Equals("history.1.action", "")
			props.Equals("history.1.input.name", "Bea Two")
			props.Etc()
		})
}

func TestChangeHistoryNeedsTheLogsPermission(t *testing.T) {
	t.Parallel()
	// The manager may edit users but not read operation logs.
	client, _, manager := manager(t)
	target := models.User{Name: "Bea", Email: "bea@example.com", Password: "unused"}
	if err := model.Create(client.Context(), &target); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&manager).Get("/admin/users/"+strconv.FormatInt(target.ID, 10)+"/edit").AssertOK().
		LoadDeferredProps().
		AssertProp("history", []any{})
}

func TestTenantHistoryKeepsToItsOwnTenant(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	var ids []string
	for _, code := range []string{"one", "ten"} {
		tenant := models.Tenant{Code: code, Name: code, Status: models.TenantReady, DatabaseURL: crypt.NewEncrypted("unused")}
		if err := model.Create(ctx, &tenant); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, strconv.FormatInt(tenant.ID, 10))
	}
	// Tenant ids 1 and 10 would share a prefix; pad the second to make sure.
	other := "/platform/tenants/" + ids[0] + "0"
	for _, row := range []models.OperationLog{
		{Method: "PUT", Path: "/platform/tenants/" + ids[0] + "/plan", Status: 302, UserID: &admin.ID},
		{Method: "POST", Path: "/platform/tenants/" + ids[0] + "/suspension", Status: 500, UserID: &admin.ID},
		{Method: "PUT", Path: other, Status: 302, UserID: &admin.ID},
		{Method: "PUT", Path: "/platform/tenants/" + ids[1], Status: 302, UserID: &admin.ID},
	} {
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/tenants/" + ids[0]).AssertOK().
		LoadDeferredProps().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("history", 1)
			props.Equals("history.0.action", "/plan")
			props.Etc()
		})
}

func TestUserEditRecordsWhatChanged(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	target := models.User{Name: "Bea", Email: "bea@example.com", Password: "unused"}
	if err := model.Create(client.Context(), &target); err != nil {
		t.Fatal(err)
	}
	path := "/admin/users/" + strconv.FormatInt(target.ID, 10)

	as.Put(path, url.Values{
		"name": {"Bea Two"}, "email": {"bea@example.com"}, "role_ids[]": {roleID(t, client, "editor")},
	}).AssertRedirect("/admin/users")

	as.Get(path + "/edit").LoadDeferredProps().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Scope("history.0.before", func(before *webtest.JSON) {
			before.Equals("name", "Bea").Equals("roles", []any{}).Equals("password_changed", false).Etc()
		})
		props.Scope("history.0.after", func(after *webtest.JSON) {
			after.Equals("name", "Bea Two").Equals("roles", []any{"Editor"}).Equals("password_changed", false).Etc()
		})
		props.Etc()
	})
}

func TestTenantProfileEditRecordsWhatChanged(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	as := client.ActingAs(&admin)

	as.PutJSON(tenantPath(tenant), map[string]any{
		"name": "Acme Corp", "notes": "Moving soon.", "tags": []string{"vip"},
	}).AssertRedirect(tenantPath(tenant))

	as.Get(tenantPath(tenant)).LoadDeferredProps().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("history.0.action", "")
		props.Scope("history.0.before", func(before *webtest.JSON) {
			before.Equals("name", "Acme").Equals("notes", nil).Equals("tags", []any{}).Etc()
		})
		props.Scope("history.0.after", func(after *webtest.JSON) {
			after.Equals("name", "Acme Corp").Equals("notes", "Moving soon.").Equals("tags", []any{"vip"}).Etc()
		})
		props.Etc()
	})
}
