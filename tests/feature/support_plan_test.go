package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
	"app/modules/support"
	"app/tests"
)

func TestTenantSupportChatFollowsThePlan(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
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
	owner.Get(acmeURL + "/support/chats").AssertForbidden()
	owner.Put(acmeURL+"/settings/support", agents(1)).AssertForbidden()
	client.NewBrowser().Get(acmeURL + "/support").AssertNotFound()
	if _, ok := tests.FindSection(owner.Get(acmeURL+"/settings").AssertOK(), "support"); ok {
		t.Fatal("settings offer support chat to a plan without it")
	}
	owner.Get(acmeURL + "/help").AssertOK()

	// Pro allows a set number of agents, and no AI translation.
	onPlan(t, client, &acme, "pro")
	if err := quota.SaveMatrix(client.Context(), map[string]quota.Limits{"pro": {support.LimitAgents: 1}}); err != nil {
		t.Fatal(err)
	}
	owner.Put(acmeURL+"/settings/support", agents(2)).AssertInvalid("agents")
	owner.Put(acmeURL+"/settings/support", agents(1)).AssertRedirect("/settings")
	section, ok := tests.FindSection(owner.Get(acmeURL+"/settings").AssertOK(), "support")
	if !ok || section["translation"] != false || section["max_agents"] != float64(1) {
		t.Fatalf("support section=%v", section)
	}
	owner.Get(acmeURL + "/support/chats").AssertOK()
	client.NewBrowser().Get(acmeURL + "/support").AssertOK()

	// Enterprise translates and has no cap.
	onPlan(t, client, &acme, "enterprise")
	owner.Put(acmeURL+"/settings/support", agents(2)).AssertRedirect("/settings")
	section, _ = tests.FindSection(owner.Get(acmeURL+"/settings").AssertOK(), "support")
	if section["translation"] != true {
		t.Fatalf("enterprise should translate: %v", section)
	}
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
