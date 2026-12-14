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

	as.Get("/members").AssertOK().AssertInertia("admin/members/Index")

	as.Post("/members", url.Values{
		"name": {"Alice"}, "phone": {"13800000000"}, "email": {"alice@example.com"},
		"note": {"VIP"}, "status": {"active"},
	}).AssertRedirect("/members")
	client.AssertDatabaseHas("members", db.Values{
		"name": "Alice", "phone": "13800000000", "email": "alice@example.com", "status": "active",
	})

	row, err := model.Query[members.Member]().Where("phone", "=", "13800000000").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/members/"+strconv.FormatInt(row.ID, 10), url.Values{
		"name": {"Alice Chen"}, "phone": {"13800000000"}, "email": {"alice@example.com"},
		"note": {""}, "status": {"disabled"},
	}).AssertRedirect("/members")
	client.AssertDatabaseHas("members", db.Values{"id": row.ID, "name": "Alice Chen", "status": "disabled"})

	as.Get("/members?status=disabled").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("status", "disabled").Count("items.data", 1).First("items.data", func(item *webtest.JSON) {
			item.Equals("name", "Alice Chen").Etc()
		})
	})

	as.Delete("/members/" + strconv.FormatInt(row.ID, 10)).AssertRedirect("/members")
	client.AssertDatabaseMissing("members", db.Values{"id": row.ID})
}

func TestEditorCanViewMembersButNotManage(t *testing.T) {
	t.Parallel()
	client, editor := seeded(t, "demo@example.com")
	as := client.ActingAs(&editor)
	as.Get("/members").AssertOK()
	as.Post("/members", url.Values{
		"name": {"Bob"}, "status": {"active"},
	}).AssertForbidden()
}
