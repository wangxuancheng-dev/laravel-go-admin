package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
	"app/modules/support"
)

func TestTenantSupportChatFollowsThePlan(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := acmeOwner(t, client)
	ids := acmeStaff(t, client, acme, 2)
	agents := func(n int) url.Values {
		values := url.Values{"mode": {"own"}, "strategy": {"least"}}
		for i, id := range ids[:n] {
			values.Set("agents["+strconv.Itoa(i)+"]", strconv.FormatInt(id, 10))
		}
		return values
	}

	// Without the feature the desk, its settings and the public page are gone;
	// Help, the platform's support, stays.
	onPlan(t, client, &acme, "free")
	owner.Get(acmeURL + "/admin/support/chats").AssertForbidden()
	owner.Put(acmeURL+"/admin/support/settings", agents(1)).AssertForbidden()
	client.NewBrowser().Get(acmeURL + "/support").AssertNotFound()
	owner.Get(acmeURL + "/admin/support/settings").AssertForbidden()
	owner.Get(acmeURL + "/admin/help").AssertOK()

	// Pro allows a set number of agents, and no AI translation.
	onPlan(t, client, &acme, "pro")
	if err := quota.SaveMatrix(client.Context(), map[string]quota.Limits{"pro": {support.LimitAgents: 1}}); err != nil {
		t.Fatal(err)
	}
	owner.Put(acmeURL+"/admin/support/settings", agents(2)).AssertInvalid("agents")
	owner.Put(acmeURL+"/admin/support/settings", agents(1)).AssertRedirect("/admin/support/settings")
	owner.Get(acmeURL + "/admin/support/settings").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("translation", false).Equals("max_agents", 1).Etc()
	})
	owner.Get(acmeURL + "/admin/support/chats").AssertOK()
	client.NewBrowser().Get(acmeURL + "/support").AssertOK()

	// Chats are numbered per workspace and sessions share one store: the chat a
	// browser started here is not the platform's chat of the same number.
	saveSupport(t, client.ActingAs(&admin), url.Values{
		"mode": {"own"}, "strategy": {"least"}, "agents[0]": {strconv.FormatInt(admin.ID, 10)},
	})
	startChat(client.NewBrowser(), "Ann", "en", "Platform secret")
	visitor := client.NewBrowser()
	visitor.Post(acmeURL+"/support", url.Values{"name": {"Bob"}, "language": {"en"}, "body": {"Hi"}}).AssertRedirect("/support")
	visitor.Get(acmeURL + "/support").AssertSee("Bob")
	visitor.Get(supportURL).AssertDontSee("Platform secret")

	// Enterprise translates and has no cap.
	onPlan(t, client, &acme, "enterprise")
	owner.Put(acmeURL+"/admin/support/settings", agents(2)).AssertRedirect("/admin/support/settings")
	owner.Get(acmeURL + "/admin/support/settings").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("translation", true).Etc()
	})
}

// acmeStaff adds n accounts to acme and returns their ids there.
func acmeStaff(t *testing.T, client *laraveltest.Client, acme models.Tenant, n int) []int64 {
	t.Helper()
	ctx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, n)
	for i := range ids {
		u := models.User{Name: "Agent " + strconv.Itoa(i), Email: "agent" + strconv.Itoa(i) + "@acme.test", Password: "x"}
		if err := model.Create(ctx, &u); err != nil {
			t.Fatal(err)
		}
		ids[i] = u.ID
	}
	return ids
}
