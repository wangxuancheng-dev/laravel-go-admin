package feature_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/module"
	"app/models"
	"app/modules/payments"
)

// fakeStripeCatalog is fakeStripe plus the invoice list, and records the
// customer each invoice request asked for.
func fakeStripeCatalog(t *testing.T) (posted map[string]url.Values, invoiceCustomers *[]string, apiBase string) {
	t.Helper()
	posted = map[string]url.Values{}
	invoiceCustomers = &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/invoices" {
			*invoiceCustomers = append(*invoiceCustomers, r.URL.Query().Get("customer"))
			_, _ = w.Write([]byte(`{"data":[{"id":"in_1","number":"INV-0001","status":"paid","currency":"usd",
				"total":2500,"created":1780000000,"hosted_invoice_url":"https://stripe.test/i/1","invoice_pdf":"https://stripe.test/i/1.pdf"}]}`))
			return
		}
		if writeStripePriceJSON(w, r) {
			return
		}
		_ = r.ParseForm()
		posted[r.URL.Path] = r.PostForm
		_, _ = w.Write([]byte(`{"id":"cs_test","url":"https://stripe.test/session"}`))
	}))
	t.Cleanup(srv.Close)
	allowStripeFake(t, srv.URL)
	return posted, invoiceCustomers, srv.URL
}

func findAddon(t *testing.T, client *laraveltest.Client, slug string) models.PlanAddon {
	t.Helper()
	addon, err := model.Query[models.PlanAddon]().Where("slug", "=", slug).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return addon
}

func addAddon(t *testing.T, client *laraveltest.Client, slug, price string, enabled bool) models.PlanAddon {
	t.Helper()
	if _, err := model.Query[models.PlanAddon]().Where("slug", "=", slug).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	addon := models.PlanAddon{Slug: slug, Name: slug, StripePrice: price, Enabled: enabled}
	if err := model.Create(client.Context(), &addon); err != nil {
		t.Fatal(err)
	}
	return addon
}

func TestOperatorsManageAddons(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	// No Stripe credential: catalog validation is off, so any price id is accepted.
	stripePrices(t, client)
	as := client.ActingAs(&admin)

	as.Post(platformURL+"/platform/addons", url.Values{
		"slug": {"seats"}, "name": {"Extra seats"}, "stripe_price": {"price_seats"}, "enabled": {"1"}, "sort": {"10"},
	}).AssertRedirect("/platform/addons")
	as.Post(platformURL+"/platform/addons", url.Values{
		"slug": {"seats"}, "name": {"Again"}, "stripe_price": {"price_other"},
	}).AssertInvalid("slug")
	as.Post(platformURL+"/platform/addons", url.Values{
		"slug": {"copycat"}, "name": {"Copycat"}, "stripe_price": {"price_seats"},
	}).AssertInvalid("stripe_price")
	as.Post(platformURL+"/platform/addons", url.Values{
		"slug": {"plan-price"}, "name": {"Plan price"}, "stripe_price": {"price_pro"},
	}).AssertInvalid("stripe_price")
	as.Post(platformURL+"/platform/addons", url.Values{
		"slug": {"unpriced"}, "name": {"Unpriced"},
	}).AssertInvalid("stripe_price")
	client.AssertDatabaseHas("plan_addons", db.Values{"slug": "seats", "stripe_price": "price_seats", "enabled": true})

	addon := findAddon(t, client, "seats")
	path := platformURL + "/platform/addons/" + strconv.FormatInt(addon.ID, 10)
	as.Get(platformURL + "/platform/addons").AssertOK().AssertInertia("platform/addons/Index")
	as.Put(path, url.Values{
		"name": {"Seats"}, "stripe_price": {"price_seats"}, "description": {"Five more users"}, "sort": {"20"},
	}).AssertRedirect("/platform/addons")
	client.AssertDatabaseHas("plan_addons", db.Values{"slug": "seats", "name": "Seats", "enabled": false, "sort": 20})

	tenant := provisionAcme(t, client)
	if err := model.Create(client.Context(), &models.TenantAddon{TenantID: tenant.ID, AddonID: addon.ID, Active: true}); err != nil {
		t.Fatal(err)
	}
	as.Delete(path).AssertRedirect("/platform/addons")
	client.AssertDatabaseHas("plan_addons", db.Values{"slug": "seats"})

	if _, err := model.Query[models.TenantAddon]().Where("addon_id", "=", addon.ID).
		Update(client.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	as.Delete(path).AssertRedirect("/platform/addons")
	client.AssertDatabaseMissing("plan_addons", db.Values{"slug": "seats"})
	client.AssertDatabaseMissing("tenant_addons", db.Values{"addon_id": addon.ID})
}

func TestCheckoutBuysAddonsOnTheSameSubscription(t *testing.T) {
	t.Parallel()
	posted, _, apiBase := fakeStripeCatalog(t)
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	stripePrices(t, client)
	provisionAcme(t, client)
	addAddon(t, client, "seats", "price_seats", true)
	addAddon(t, client, "support", "price_support", true)
	addAddon(t, client, "retired", "price_retired", false)
	acme := acmeOwner(t, client)

	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("addons", []map[string]string{
			{"slug": "seats", "name": "seats", "description": ""},
			{"slug": "support", "name": "support", "description": ""},
		}).
		AssertProp("subscribed", false)

	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "addons": []string{"nope"}}).
		AssertInvalid("addons.0")
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "addons": []string{"retired"}}).
		AssertInvalid("addons.0")

	acme.WithHeader("X-Inertia", "true").
		PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "enterprise", "addons": []string{"support", "seats", "seats"}}).
		AssertStatus(http.StatusConflict).
		AssertHeader("X-Inertia-Location", "https://stripe.test/session")
	sent := posted["/v1/checkout/sessions"]
	for key, want := range map[string]string{
		"line_items[0][price]":                     "price_enterprise",
		"line_items[1][price]":                     "price_seats",
		"line_items[2][price]":                     "price_support",
		"line_items[2][quantity]":                  "1",
		"metadata[addons]":                         "seats,support",
		"subscription_data[metadata][addons]":      "seats,support",
		"subscription_data[metadata][tenant_code]": "acme",
	} {
		if got := sent.Get(key); got != want {
			t.Fatalf("%s=%q, want %q (%v)", key, got, want, sent)
		}
	}
	if sent.Has("line_items[3][price]") {
		t.Fatalf("repeated add-on became a line item: %v", sent)
	}

	acme.Post(acmeURL+"/admin/billing/checkout", url.Values{"plan": {"pro"}}).AssertRedirect("https://stripe.test/session")
	if got := posted["/v1/checkout/sessions"]; got.Has("line_items[1][price]") || got.Has("metadata[addons]") {
		t.Fatalf("plain checkout carries add-ons: %v", got)
	}
}

func TestCheckoutAutomaticTaxIsOptIn(t *testing.T) {
	t.Parallel()
	posted, _, apiBase := fakeStripeCatalog(t)
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	acme := acmeOwner(t, client)

	acme.Post(acmeURL+"/admin/billing/checkout", url.Values{"plan": {"pro"}}).AssertRedirect("https://stripe.test/session")
	if sent := posted["/v1/checkout/sessions"]; sent.Has("automatic_tax[enabled]") || sent.Has("customer_update[address]") {
		t.Fatalf("tax sent while off: %v", sent)
	}

	if _, err := model.Query[payments.Credential]().Where("provider", "=", "stripe").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	seedStripeCred(t, client, apiBase, map[string]string{"automatic_tax": "true"})

	acme.Post(acmeURL+"/admin/billing/checkout", url.Values{"plan": {"pro"}}).AssertRedirect("https://stripe.test/session")
	sent := posted["/v1/checkout/sessions"]
	if sent.Get("automatic_tax[enabled]") != "true" {
		t.Fatalf("automatic tax missing: %v", sent)
	}
	if sent.Has("customer_update[address]") {
		t.Fatalf("customer_update sent without a customer: %v", sent)
	}

	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).Update(client.Context(), db.Values{"stripe_customer_id": "cus_1"}); err != nil {
		t.Fatal(err)
	}
	acme.Post(acmeURL+"/admin/billing/checkout", url.Values{"plan": {"pro"}}).AssertRedirect("https://stripe.test/session")
	sent = posted["/v1/checkout/sessions"]
	if sent.Get("automatic_tax[enabled]") != "true" || sent.Get("customer_update[address]") != "auto" {
		t.Fatalf("tax with a customer: %v", sent)
	}
}

func subscriptionItems(prices ...string) map[string]any {
	var data []any
	for _, price := range prices {
		data = append(data, map[string]any{"price": map[string]any{"id": price}})
	}
	return map[string]any{"data": data}
}

func TestSubscriptionWebhooksKeepTheBasePlanAndSyncAddons(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	seats := addAddon(t, client, "seats", "price_seats", true)
	support := addAddon(t, client, "support", "price_support", true)
	onPlan(t, client, &tenant, "free")
	stripe := client.NewBrowser()

	// The add-on may come first in the line items; the plan is still the plan price.
	sendStripeEvent(t, stripe, "customer.subscription.created", map[string]any{
		"id": "sub_1", "customer": "cus_1", "status": "active",
		"metadata": map[string]any{"tenant_code": "acme"},
		"items":    subscriptionItems("price_seats", "price_enterprise", "price_support", "price_unknown"),
	})
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "enterprise", "stripe_subscription_id": "sub_1"})
	client.AssertDatabaseHas("tenant_addons", db.Values{"tenant_id": tenant.ID, "addon_id": seats.ID, "active": true})
	client.AssertDatabaseHas("tenant_addons", db.Values{"tenant_id": tenant.ID, "addon_id": support.ID, "active": true})

	// Dropping an add-on in the portal deactivates it and keeps the plan.
	sendStripeEvent(t, stripe, "customer.subscription.updated", map[string]any{
		"id": "sub_1", "customer": "cus_1", "status": "active",
		"items": subscriptionItems("price_enterprise", "price_seats"),
	})
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "enterprise"})
	client.AssertDatabaseHas("tenant_addons", db.Values{"tenant_id": tenant.ID, "addon_id": seats.ID, "active": true})
	client.AssertDatabaseHas("tenant_addons", db.Values{"tenant_id": tenant.ID, "addon_id": support.ID, "active": false})

	acmeOwner(t, client).Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("active_addons", []map[string]string{{"slug": "seats", "name": "seats", "description": ""}}).
		AssertProp("subscribed", true)

	prepaid := date.Now(client.Context()).Add(20 * 24 * time.Hour)
	if _, err := db.Table("tenants").WhereEq("id", tenant.ID).Update(client.Context(), db.Values{
		"plan_expires_at": prepaid,
	}); err != nil {
		t.Fatal(err)
	}
	sendStripeEvent(t, stripe, "customer.subscription.deleted", map[string]any{
		"id": "sub_1", "customer": "cus_1", "status": "canceled",
		"items": subscriptionItems("price_enterprise", "price_seats"),
	})
	client.AssertDatabaseHas("tenants", db.Values{"id": tenant.ID, "plan": "free"})
	client.AssertDatabaseMissing("tenant_addons", db.Values{"tenant_id": tenant.ID, "active": true})
	fresh, err := model.Find[models.Tenant](client.Context(), tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.PlanExpiresAt == nil || !fresh.PlanExpiresAt.UTC().Truncate(time.Second).Equal(prepaid.UTC().Truncate(time.Second)) {
		t.Fatalf("subscription delete cleared prepaid expiry: %v", fresh.PlanExpiresAt)
	}
}

func TestCheckoutWebhookKeepsOperatorPlanDates(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, "", nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	trial := date.Now(client.Context()).Add(10 * 24 * time.Hour)
	expires := date.Now(client.Context()).Add(40 * 24 * time.Hour)
	if _, err := db.Table("tenants").WhereEq("id", tenant.ID).Update(client.Context(), db.Values{
		"plan": "pro", "trial_ends_at": trial, "plan_expires_at": expires,
	}); err != nil {
		t.Fatal(err)
	}

	sendStripeEvent(t, client.NewBrowser(), "checkout.session.completed", map[string]any{
		"id": "cs_1", "client_reference_id": tenant.Code, "customer": "cus_1", "subscription": "sub_1",
		"metadata": map[string]any{"plan": "enterprise"},
	})

	fresh, err := model.Find[models.Tenant](client.Context(), tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Plan != "enterprise" || fresh.TrialEndsAt == nil || fresh.PlanExpiresAt == nil ||
		!fresh.TrialEndsAt.UTC().Truncate(time.Second).Equal(trial.UTC().Truncate(time.Second)) ||
		!fresh.PlanExpiresAt.UTC().Truncate(time.Second).Equal(expires.UTC().Truncate(time.Second)) {
		t.Fatalf("checkout changed operator dates: plan=%s trial=%v expires=%v want trial=%v expires=%v",
			fresh.Plan, fresh.TrialEndsAt, fresh.PlanExpiresAt, trial, expires)
	}
}

func TestBillingInvoicesListTheCustomersStripeInvoices(t *testing.T) {
	t.Parallel()
	_, customers, apiBase := fakeStripeCatalog(t)
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	seedStripeCred(t, client, apiBase, nil)
	stripePrices(t, client)
	tenant := provisionAcme(t, client)
	acme := acmeOwner(t, client)

	acme.Get(acmeURL+"/admin/billing/invoices").AssertOK().
		AssertInertia("admin/billing/Invoices").
		AssertProp("invoices", []any{}).
		AssertProp("load_failed", false)
	if len(*customers) != 0 {
		t.Fatalf("asked Stripe for invoices without a customer: %v", *customers)
	}

	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).Update(client.Context(), db.Values{"stripe_customer_id": "cus_1"}); err != nil {
		t.Fatal(err)
	}
	page := acme.Get(acmeURL + "/admin/billing/invoices").AssertOK().AssertInertia("admin/billing/Invoices")
	invoices := page.Prop[[]module.PaymentInvoice]("invoices")
	if len(*customers) != 1 || (*customers)[0] != "cus_1" {
		t.Fatalf("invoice customers = %v", *customers)
	}
	if len(invoices) != 1 || invoices[0].Number != "INV-0001" || invoices[0].Amount != 2500 ||
		invoices[0].PDFURL != "https://stripe.test/i/1.pdf" || invoices[0].HostedURL != "https://stripe.test/i/1" {
		t.Fatalf("invoices = %+v", invoices)
	}

	client.NewBrowser().Get(acmeURL + "/admin/billing/invoices").AssertRedirect(acmeURL + "/login")
}
