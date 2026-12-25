package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/features"
	"app/internal/quota"
	"app/models"
)

func TestOperatorsAddPlansThatStartFromAnother(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	setLimit(t, client, "pro", quota.Users, 7)
	as := client.ActingAs(&admin)

	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"pro-yearly"}, "name": {"Pro yearly"}, "based_on": {"pro"}, "sort": {"25"},
	}).AssertRedirect("/platform/plans")
	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"pro-yearly"}, "name": {"Again"}, "based_on": {"pro"},
	}).AssertInvalid("slug")
	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"other"}, "name": {"Other"}, "based_on": {"nope"},
	}).AssertInvalid("based_on")

	client.AssertDatabaseHas("plans", db.Values{"slug": "pro-yearly", "tier": "pro"})
	if got := features.Plans(client.Context()); len(got) != 4 || got[2] != "pro-yearly" {
		t.Fatalf("plans %v, want pro-yearly between pro and enterprise", got)
	}
	if !features.PlanHas(client.Context(), "pro-yearly", features.Webhooks) || features.PlanHas(client.Context(), "pro-yearly", features.SSO) {
		t.Fatal("pro-yearly should have pro's features")
	}
	quota.EnsureLoaded(client.Context())
	if got := quota.ForPlan(client.Context(), "pro-yearly")[quota.Users]; got != 7 {
		t.Fatalf("pro-yearly allows %d users, want pro's saved 7", got)
	}

	path := platformURL + "/platform/tenants/" + strconv.FormatInt(tenant.ID, 10)
	as.Put(path+"/plan", url.Values{"plan": {"pro-yearly"}, "tz": {"UTC"}}).AssertRedirect(path)
	as.Put(path+"/plan", url.Values{"plan": {"gold"}, "tz": {"UTC"}}).AssertInvalid("plan")
	acmeOwner(t, client).Get(acmeURL+"/admin/billing/plan").AssertOK().AssertProp("plan", "Pro yearly")

	plan := findPlan(t, client, "pro-yearly")
	planURL := platformURL + "/platform/plans/" + strconv.FormatInt(plan.ID, 10)
	as.Delete(planURL).AssertRedirect("/platform/plans")
	client.AssertDatabaseHas("plans", db.Values{"slug": "pro-yearly"})

	tenant = findTenant(t, client, "acme")
	onPlan(t, client, &tenant, "pro")
	as.Delete(planURL).AssertRedirect("/platform/plans")
	client.AssertDatabaseMissing("plans", db.Values{"slug": "pro-yearly"})
	client.AssertDatabaseMissing("plan_entitlements", db.Values{"plan": "pro-yearly"})
	client.AssertDatabaseMissing("plan_limits", db.Values{"plan": "pro-yearly"})

	free := findPlan(t, client, models.FreePlan)
	as.Delete(platformURL + "/platform/plans/" + strconv.FormatInt(free.ID, 10)).AssertRedirect("/platform/plans")
	client.AssertDatabaseHas("plans", db.Values{"slug": models.FreePlan})
}

func TestOnlyPricedSelfServePlansAreSoldAtCheckout(t *testing.T) {
	t.Parallel()
	stripe, apiBase := fakeStripe(t)
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	provisionAcme(t, client)
	as := client.ActingAs(&admin)
	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"team"}, "name": {"Team"}, "based_on": {"pro"},
		"stripe_price": {"price_team"}, "self_serve": {"1"},
	}).AssertRedirect("/platform/plans")
	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"copycat"}, "name": {"Copycat"}, "based_on": {"pro"}, "stripe_price": {"price_team"},
	}).AssertInvalid("stripe_price")

	acme := acmeOwner(t, client)
	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("offers", []map[string]string{{"slug": "team", "name": "Team"}})
	acme.Post(acmeURL+"/admin/billing/checkout", url.Values{"plan": {"enterprise"}}).AssertInvalid("plan")
	acme.Post(acmeURL+"/admin/billing/checkout", url.Values{"plan": {"team"}}).AssertRedirect("https://stripe.test/session")
	if got := stripe["/v1/checkout/sessions"].Get("line_items[0][price]"); got != "price_team" {
		t.Fatalf("price=%q", got)
	}

	sendStripeEvent(t, client.NewBrowser(), "customer.subscription.created", map[string]any{
		"customer": "cus_1", "status": "active",
		"metadata": map[string]any{"tenant_code": "acme"},
		"items":    map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_team"}}}},
	})
	client.AssertDatabaseHas("tenants", db.Values{"code": "acme", "plan": "team"})
}

func TestPlanFormListsStripePricesAndMatchesCurrency(t *testing.T) {
	t.Parallel()
	_, apiBase := fakeStripe(t)
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	as := client.ActingAs(&admin)

	as.Get(platformURL+"/platform/plans/create").AssertOK().
		AssertInertia("platform/plans/Form").
		AssertProp("stripe_prices.0.id", "price_team").
		AssertProp("stripe_prices.0.currency", "usd").
		AssertProp("stripe_prices_url", "https://dashboard.stripe.com/prices")

	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"usd-plan"}, "name": {"USD plan"}, "based_on": {"pro"},
		"stripe_price": {"price_team"}, "pay_currency": {"cny"}, "self_serve": {"1"},
	}).AssertInvalid("stripe_price")

	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"usd-plan"}, "name": {"USD plan"}, "based_on": {"pro"},
		"stripe_price": {"price_missing"}, "pay_currency": {"usd"}, "self_serve": {"1"},
	}).AssertInvalid("stripe_price")

	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"usd-plan"}, "name": {"USD plan"}, "based_on": {"pro"},
		"stripe_price": {"price_team"}, "pay_currency": {"usd"}, "self_serve": {"1"},
	}).AssertRedirect("/platform/plans")
	client.AssertDatabaseHas("plans", db.Values{
		"slug": "usd-plan", "stripe_price": "price_team", "pay_currency": "usd",
	})

	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"cny-plan"}, "name": {"CNY plan"}, "based_on": {"pro"},
		"stripe_price": {"price_cny"}, "pay_currency": {"cny"}, "self_serve": {"1"},
	}).AssertRedirect("/platform/plans")
}

func TestPlanFormAllowsStripePriceWhenStripeIsOff(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	as := client.ActingAs(&admin)

	as.Get(platformURL+"/platform/plans/create").AssertOK().
		AssertInertia("platform/plans/Form").
		AssertProp("stripe_prices", []any{}).
		AssertProp("stripe_prices_url", "")

	as.Post(platformURL+"/platform/plans", url.Values{
		"slug": {"manual"}, "name": {"Manual"}, "based_on": {"pro"},
		"stripe_price": {"price_manual"}, "self_serve": {"1"},
	}).AssertRedirect("/platform/plans")
	client.AssertDatabaseHas("plans", db.Values{"slug": "manual", "stripe_price": "price_manual"})
}

func findPlan(t *testing.T, client *laraveltest.Client, slug string) models.Plan {
	t.Helper()
	plan, err := model.Query[models.Plan]().Where("slug", "=", slug).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return plan
}
