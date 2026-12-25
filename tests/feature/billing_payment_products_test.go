package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/features"
	"app/models"
	"app/modules/billing"
	"app/modules/payments"
)

func priceProPlan(t *testing.T, client *laraveltest.Client, amount int64, currency string) {
	t.Helper()
	if _, err := db.Table("plans").Where("slug", "=", "pro").Update(client.Context(), db.Values{
		"self_serve": true, "pay_amount": amount, "pay_currency": currency, "pay_days": 30,
	}); err != nil {
		t.Fatal(err)
	}
	features.Invalidate(client.Context())
}

func acmeTenant(t *testing.T, client *laraveltest.Client) models.Tenant {
	t.Helper()
	tenant, err := model.Query[models.Tenant]().Where("code", "=", "acme").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return tenant
}

func payBilling(t *testing.T, acme *laraveltest.Client, client *laraveltest.Client, productID int64) payments.Payment {
	t.Helper()
	acme.WithHeader("X-Inertia", "true").
		PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "product_id": productID}).
		AssertStatus(http.StatusConflict)
	payment, err := model.Query[payments.Payment]().Where("source", "=", "billing").OrderByDesc("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.NewBrowser().Post(platformURL+"/payments/fakepay/notify", url.Values{
		"payment_id": {strconv.FormatInt(payment.ID, 10)}, "status": {"paid"},
	}).AssertOK()
	return payment
}

func TestBillingRenewsThePlanThroughAPaymentProduct(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	priceProPlan(t, client, 100, "VND")
	product := seedFakePayProduct(t, client, payments.ScopeBilling)
	acme := acmeOwner(t, client)

	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("pay_methods", []map[string]any{{"id": product.ID, "name": "Fake QR", "provider": "fakepay", "currency": "VND"}}).
		AssertProp("pay_options.0.slug", "pro").
		AssertProp("pay_options.0.amount", 100).
		AssertProp("pay_options.0.period_unit", "day").
		AssertProp("pay_options.0.days", 30)

	first := payBilling(t, acme, client, product.ID)
	if first.Amount != 10000 || first.Currency != "vnd" || first.Source != "billing" || first.SourceID != "acme" {
		t.Fatalf("payment = %+v", first)
	}
	if got := first.Meta(); got["plan"] != "pro" || got["tenant_code"] != "acme" || got["product_id"] != strconv.FormatInt(product.ID, 10) {
		t.Fatalf("metadata = %v", got)
	}
	// The channel calls back on the platform host, where the payment lives.
	if got := fakePayCheckout(t, first.ID).Params["callback_url"]; got != platformURL+"/payments/fakepay/notify" {
		t.Fatalf("callback_url = %q", got)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": first.ID, "status": "paid"})

	renewed := acmeTenant(t, client)
	if renewed.Plan != "pro" || renewed.PlanExpiresAt == nil {
		t.Fatalf("tenant = %s until %v", renewed.Plan, renewed.PlanExpiresAt)
	}
	if d := time.Until(*renewed.PlanExpiresAt); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("plan runs %s, want about 30 days", d)
	}

	// Paying again extends from the current expiry instead of restarting.
	firstExpiry := *renewed.PlanExpiresAt
	payBilling(t, acme, client, product.ID)
	again := acmeTenant(t, client)
	if want := firstExpiry.AddDate(0, 0, 30); !again.PlanExpiresAt.Equal(want) {
		t.Fatalf("expires %v, want %v", again.PlanExpiresAt, want)
	}

	// A repeated callback for a paid payment extends nothing.
	client.NewBrowser().Post(platformURL+"/payments/fakepay/notify", url.Values{
		"payment_id": {strconv.FormatInt(first.ID, 10)}, "status": {"paid"},
	}).AssertOK()
	if still := acmeTenant(t, client); !still.PlanExpiresAt.Equal(*again.PlanExpiresAt) {
		t.Fatalf("repeated notify moved expiry to %v", still.PlanExpiresAt)
	}
}

func TestBillingPaymentProductMustFitTheCheckout(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	priceProPlan(t, client, 100, "VND")
	collectOnly := seedFakePayProduct(t, client, payments.ScopeCollect)
	usable := seedFakePayProduct(t, client, payments.ScopeBoth)
	acme := acmeOwner(t, client)

	// Only billing-scoped products are offered.
	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("pay_methods.0.id", usable.ID).
		AssertPropMissing("pay_methods.1")

	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "product_id": collectOnly.ID}).
		AssertInvalid("product_id")
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "product_id": 9999}).
		AssertInvalid("product_id")
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "product_id": usable.ID, "addons": []string{"seats"}}).
		AssertInvalid("addons.0")
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "enterprise", "product_id": usable.ID}).
		AssertInvalid("plan")

	// A plan priced in another currency can't be bought with it.
	priceProPlan(t, client, 100, "CNY")
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "product_id": usable.ID}).
		AssertInvalid("plan")
	acme.Get(acmeURL + "/admin/billing").AssertOK().AssertPropMissing("pay_options.0")

	// Workspaces with a Stripe subscription renew through Stripe.
	priceProPlan(t, client, 100, "VND")
	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).
		Update(client.Context(), db.Values{"stripe_subscription_id": "sub_1"}); err != nil {
		t.Fatal(err)
	}
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "product_id": usable.ID}).
		AssertInvalid("plan")

	if n, err := model.Query[payments.Payment]().Where("source", "=", "billing").Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("billing payments = %d, %v", n, err)
	}
}

func TestBillingRenewUsesTenantIDAndAppliesOnce(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	client.FreezeSecond()
	tenant := provisionAcme(t, client)
	trial := date.Now(client.Context()).Add(10 * 24 * time.Hour)
	if _, err := db.Table("tenants").WhereEq("id", tenant.ID).Update(client.Context(), db.Values{
		"plan": "pro", "trial_ends_at": trial, "plan_expires_at": nil,
	}); err != nil {
		t.Fatal(err)
	}
	payment := payments.Payment{
		Provider: "fakepay", Status: payments.StatusPaid, Source: "billing", SourceID: tenant.Code,
		Amount: 100, Currency: "vnd", IdempotencyKey: "billing-renew-by-id",
		Metadata: `{"billing_mode":"product","plan":"pro","tenant_id":"` +
			strconv.FormatInt(tenant.ID, 10) + `","period_days":"30"}`,
	}
	if err := model.Create(client.Context(), &payment); err != nil {
		t.Fatal(err)
	}

	if err := billing.Renew(client.Context(), payments.Paid{Payment: payment}); err != nil {
		t.Fatal(err)
	}
	renewed := acmeTenant(t, client)
	if renewed.PlanExpiresAt == nil {
		t.Fatal("expected a plan expiry")
	}
	if want := trial.AddDate(0, 0, 30); !renewed.PlanExpiresAt.Equal(want) {
		t.Fatalf("expires %v, want %v", renewed.PlanExpiresAt, want)
	}
	applied, err := model.Find[payments.Payment](client.Context(), payment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if applied.BillingAppliedAt == nil {
		t.Fatal("expected billing payment to be marked applied")
	}

	if err := billing.Renew(client.Context(), payments.Paid{Payment: payment}); err != nil {
		t.Fatal(err)
	}
	if again := acmeTenant(t, client); !again.PlanExpiresAt.Equal(*renewed.PlanExpiresAt) {
		t.Fatalf("repeated renewal moved expiry to %v", again.PlanExpiresAt)
	}
}

func TestBillingRenewRejectsMismatchedTenantMetadata(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	payment := payments.Payment{
		Provider: "fakepay", Status: payments.StatusPaid, Source: "billing", SourceID: tenant.Code,
		Amount: 100, Currency: "vnd", IdempotencyKey: "billing-renew-mismatch",
		Metadata: `{"billing_mode":"product","plan":"pro","tenant_id":"` +
			strconv.FormatInt(tenant.ID, 10) + `","tenant_code":"reused","period_days":"30"}`,
	}
	if err := model.Create(client.Context(), &payment); err != nil {
		t.Fatal(err)
	}

	if err := billing.Renew(client.Context(), payments.Paid{Payment: payment}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "billing_applied_at": nil})
	if got := acmeTenant(t, client); got.PlanExpiresAt != nil {
		t.Fatalf("mismatched metadata renewed tenant until %v", got.PlanExpiresAt)
	}
}

func TestBillingRenewRejectsPaymentFromBeforeTenantCreation(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	client.FreezeSecond()
	tenant := provisionAcme(t, client)
	payment := payments.Payment{
		Provider: "fakepay", Status: payments.StatusPaid, Source: "billing", SourceID: tenant.Code,
		Amount: 100, Currency: "vnd", IdempotencyKey: "billing-renew-reused-code",
		Metadata: `{"billing_mode":"product","plan":"pro","tenant_id":"` +
			strconv.FormatInt(tenant.ID, 10) + `","tenant_code":"` + tenant.Code + `","period_days":"30"}`,
	}
	if err := model.Create(client.Context(), &payment); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("tenants").WhereEq("id", tenant.ID).Update(client.Context(), db.Values{
		"created_at": payment.CreatedAt.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	if err := billing.Renew(client.Context(), payments.Paid{Payment: payment}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "billing_applied_at": nil})
	if got := acmeTenant(t, client); got.PlanExpiresAt != nil {
		t.Fatalf("old payment renewed replacement tenant until %v", got.PlanExpiresAt)
	}
}

func TestOperatorsPricePlansForPaymentProducts(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	as := client.ActingAs(&admin)
	plan, err := model.Query[models.Plan]().Where("slug", "=", "pro").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := platformURL + "/platform/plans/" + strconv.FormatInt(plan.ID, 10)

	as.Get(path+"/edit").AssertOK().
		AssertInertia("platform/plans/Form").
		AssertProp("currencies.0.code", "CNY")

	as.Put(path, url.Values{"name": {"Pro"}, "sort": {"20"}, "pay_amount": {"100"}}).
		AssertInvalid("pay_currency")
	as.Put(path, url.Values{
		"name": {"Pro"}, "sort": {"20"}, "self_serve": {"1"},
		"pay_amount": {"100"}, "pay_currency": {"zzz"}, "pay_days": {"31"},
	}).AssertInvalid("pay_currency")
	as.Put(path, url.Values{
		"name": {"Pro"}, "sort": {"20"}, "self_serve": {"1"},
		"pay_amount": {"100"}, "pay_currency": {"VND"}, "pay_days": {"31"},
	}).AssertRedirect("/platform/plans")
	client.AssertDatabaseHas("plans", db.Values{
		"slug": "pro", "pay_amount": int64(100), "pay_currency": "vnd",
		"pay_period_unit": "day", "pay_days": 31,
	})

	as.Put(path, url.Values{
		"name": {"Pro"}, "sort": {"20"}, "self_serve": {"1"},
		"pay_amount": {"100"}, "pay_currency": {"VND"},
		"pay_period_unit": {"month"}, "pay_days": {"1"},
	}).AssertRedirect("/platform/plans")
	client.AssertDatabaseHas("plans", db.Values{
		"slug": "pro", "pay_period_unit": "month", "pay_days": 1,
	})
}
