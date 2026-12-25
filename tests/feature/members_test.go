package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/modules/members"
)

func TestAdminManagesMembers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Get("/admin/members").AssertOK().AssertInertia("admin/members/Index")

	as.Post("/admin/members", url.Values{
		"name": {"Alice"}, "phone": {"13800000000"}, "email": {"alice@example.com"},
		"note": {"VIP"}, "status": {"active"},
	}).AssertRedirect("/admin/members")
	client.AssertDatabaseHas("members", db.Values{
		"name": "Alice", "phone": "13800000000", "email": "alice@example.com", "status": "active",
	})

	row, err := model.Query[members.Member]().Where("phone", "=", "13800000000").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/admin/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Alice Chen"}, "phone": {"13800000000"}, "email": {"alice@example.com"},
		"note": {""}, "status": {"disabled"},
	}).AssertRedirect("/admin/members")
	client.AssertDatabaseHas("members", db.Values{"id": row.ID, "name": "Alice Chen", "status": "disabled"})

	as.Get("/admin/members?status=disabled").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("status", "disabled").Count("items.data", 1).First("items.data", func(item *webtest.JSON) {
			item.Equals("name", "Alice Chen").Etc()
		})
	})

	as.Delete("/admin/members/" + strconv.FormatInt(row.ID, 10)).AssertRedirect("/admin/members")
	client.AssertDatabaseMissing("members", db.Values{"id": row.ID})
}

func TestEditorCanViewMembersButNotManage(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")
	as := client.ActingAs(&editor)
	as.Get("/admin/members").AssertOK()
	as.Post("/admin/members", url.Values{
		"name": {"Bob"}, "status": {"active"},
	}).AssertForbidden()
}
