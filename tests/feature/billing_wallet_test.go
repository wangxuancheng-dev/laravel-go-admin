package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/features"
	"app/internal/tenancy"
	"app/modules/payments"
	"app/modules/wallet"
)

func TestBillingRenewsThePlanFromWalletBalance(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	client.FreezeSecond()
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	priceProPlan(t, client, 100, "VND")

	tenantCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 100, Amount: 20000,
		Key: "seed-billing-wallet", Note: "test",
	}); err != nil {
		t.Fatal(err)
	}

	acme := acmeOwner(t, client)
	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("wallet_options.0.slug", "pro").
		AssertProp("wallet_options.0.amount", 100).
		AssertProp("wallet_options.0.scale", 100).
		AssertProp("wallet_balances.0.currency", "VND").
		AssertProp("wallet_balances.0.scale", 100).
		AssertProp("wallet_balances.0.balance", 20000)

	acme.WithHeader("Idempotency-Key", "wallet-renew-1").
		PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "wallet": true}).
		AssertRedirect("/admin/billing")

	renewed := acmeTenant(t, client)
	if renewed.Plan != "pro" || renewed.PlanExpiresAt == nil {
		t.Fatalf("tenant = %s until %v", renewed.Plan, renewed.PlanExpiresAt)
	}
	if d := time.Until(*renewed.PlanExpiresAt); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("plan runs %s, want about 30 days", d)
	}
	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertProp("plan.slug", "pro").
		AssertProp("plan_expires_at", renewed.PlanExpiresAt.UTC().Format(time.RFC3339Nano))

	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 10000 {
		t.Fatalf("balance = %d, want 10000", account.Balance)
	}

	payment, err := model.Query[payments.Payment]().Where("idempotency_key", "=", "billing-wallet:acme:pro:wallet-renew-1").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if payment.Provider != "wallet" || payment.Status != payments.StatusPaid || payment.Amount != 10000 {
		t.Fatalf("payment = %+v", payment)
	}
	if payment.BillingAppliedAt == nil {
		t.Fatal("expected billing_applied_at")
	}

	// Same idempotency key does not debit or extend again.
	firstExpiry := *renewed.PlanExpiresAt
	acme.WithHeader("Idempotency-Key", "wallet-renew-1").
		PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "wallet": true}).
		AssertRedirect("/admin/billing")
	if again := acmeTenant(t, client); !again.PlanExpiresAt.Equal(firstExpiry) {
		t.Fatalf("duplicate renew moved expiry to %v", again.PlanExpiresAt)
	}
	account, err = model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 10000 {
		t.Fatalf("balance after duplicate = %d", account.Balance)
	}

	// A new payment extends from the current expiry.
	acme.WithHeader("Idempotency-Key", "wallet-renew-2").
		PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "wallet": true}).
		AssertRedirect("/admin/billing")
	stacked := acmeTenant(t, client)
	if want := firstExpiry.AddDate(0, 0, 30); !stacked.PlanExpiresAt.Equal(want) {
		t.Fatalf("expires %v, want %v", stacked.PlanExpiresAt, want)
	}
	account, err = model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 0 {
		t.Fatalf("balance after second renew = %d", account.Balance)
	}
}

func TestBillingWalletRenewRequiresEnoughBalance(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	priceProPlan(t, client, 100, "VND")

	tenantCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 100, Amount: 5000,
		Key: "seed-billing-wallet-short", Note: "test",
	}); err != nil {
		t.Fatal(err)
	}

	acme := acmeOwner(t, client)
	acme.Get(acmeURL+"/admin/billing").AssertOK().
		AssertPropMissing("wallet_options.0").
		AssertProp("wallet_balances.0.balance", 5000)
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "wallet": true}).
		AssertInvalid("plan")

	if n, err := model.Query[payments.Payment]().Where("provider", "=", "wallet").Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("wallet payments = %d, %v", n, err)
	}
	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 5000 {
		t.Fatalf("balance = %d", account.Balance)
	}
}

func TestBillingWalletRenewStartsNowWhenSwitchingPlans(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	client.FreezeSecond()
	tenant := provisionAcme(t, client)
	later := date.Now(client.Context()).Add(20 * 24 * time.Hour)
	if _, err := db.Table("tenants").WhereEq("id", tenant.ID).Update(client.Context(), db.Values{
		"plan": "enterprise", "plan_expires_at": later, "trial_ends_at": nil,
	}); err != nil {
		t.Fatal(err)
	}
	priceProPlan(t, client, 50, "VND")

	tenantCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 1, Amount: 50,
		Key: "seed-billing-wallet-switch", Note: "test",
	}); err != nil {
		t.Fatal(err)
	}

	acme := acmeOwner(t, client)
	acme.WithHeader("Idempotency-Key", "wallet-switch-pro").
		PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "wallet": true}).
		AssertRedirect("/admin/billing")

	switched := acmeTenant(t, client)
	if switched.Plan != "pro" || switched.PlanExpiresAt == nil {
		t.Fatalf("tenant = %s until %v", switched.Plan, switched.PlanExpiresAt)
	}
	want := date.Now(client.Context()).AddDate(0, 0, 30)
	if !switched.PlanExpiresAt.Equal(want) {
		t.Fatalf("expires %v, want %v (from now, not leftover enterprise time)", switched.PlanExpiresAt, want)
	}
}

func TestAWalletRenewalKeyPaysForOnePlanOnly(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	priceProPlan(t, client, 1, "VND")
	if _, err := db.Table("plans").Where("slug", "=", "enterprise").Update(client.Context(), db.Values{
		"self_serve": true, "pay_amount": 100, "pay_currency": "VND", "pay_days": 30,
	}); err != nil {
		t.Fatal(err)
	}
	features.Invalidate(client.Context())
	tenantCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{Currency: "VND", Scale: 1, Amount: 201, Key: "seed-one-plan"}); err != nil {
		t.Fatal(err)
	}

	acme := acmeOwner(t, client).WithHeader("Idempotency-Key", "one-key")
	for _, plan := range []string{"pro", "enterprise"} {
		acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": plan, "wallet": true}).
			AssertRedirect("/admin/billing")
	}
	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil || account.Balance != 100 {
		t.Fatalf("balance = %d, %v, want both plans paid", account.Balance, err)
	}
	if got := acmeTenant(t, client).Plan; got != "enterprise" {
		t.Fatalf("plan = %s", got)
	}
}

func TestBillingWalletCheckoutRejectsProductComboAndStripeSub(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	onPlan(t, client, &tenant, "free")
	priceProPlan(t, client, 100, "VND")
	product := seedFakePayProduct(t, client, payments.ScopeBilling)

	tenantCtx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 100, Amount: 10000,
		Key: "seed-billing-wallet-combo", Note: "test",
	}); err != nil {
		t.Fatal(err)
	}

	acme := acmeOwner(t, client)
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{
		"plan": "pro", "wallet": true, "product_id": product.ID,
	}).AssertInvalid("product_id")

	if _, err := db.Table("tenants").Where("id", "=", tenant.ID).
		Update(client.Context(), db.Values{"stripe_subscription_id": "sub_wallet"}); err != nil {
		t.Fatal(err)
	}
	acme.PostJSON(acmeURL+"/admin/billing/checkout", map[string]any{"plan": "pro", "wallet": true}).
		AssertInvalid("plan")
}
