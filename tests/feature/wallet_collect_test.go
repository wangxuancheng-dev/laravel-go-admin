package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/modules/payments"
	"app/modules/wallet"
)

// The wallet is money the platform holds for a workspace: it renews plans and
// is paid out. What a workspace collects on its own merchant account never
// reached the platform.
func TestOnlyMoneyThePlatformCollectedCreditsAWorkspaceWallet(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	ctx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	owner := acmeOwner(t, client)
	pay := func(source string, productID int64) {
		t.Helper()
		if err := model.Create(ctx, &payments.CollectMethod{Source: source, SourceID: productID, Enabled: true}); err != nil {
			t.Fatal(err)
		}
		client.NewBrowser().PostJSON(acmeURL+"/api/public/v1/payments/collect", map[string]any{
			"source": source, "source_id": productID, "amount": 10, "user_id": source,
		}).AssertOK()
		payment, err := model.Query[payments.Payment]().Where("source_id", "=", source).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		client.NewBrowser().Post(acmeURL+"/payments/fakepay/notify", url.Values{
			"payment_id": {strconv.FormatInt(payment.ID, 10)}, "status": {payments.StatusPaid},
		}).AssertOK()
		if payment, err = model.Find[payments.Payment](ctx, payment.ID); err != nil || payment.Status != payments.StatusPaid {
			t.Fatalf("payment = %s, %v", payment.Status, err)
		}
	}

	pay(payments.CollectSourceLocal, seedFakePayProductOn(t, ctx, payments.ScopeCollect).ID)
	if n, err := model.Query[wallet.Entry]().Count(ctx); err != nil || n != 0 {
		t.Fatalf("%d entries for money the workspace collected itself, %v", n, err)
	}
	owner.Get(acmeURL+"/admin/wallet").AssertOK().AssertProp("can_top_up", false)

	granted := seedFakePayProduct(t, client, payments.ScopeCollect)
	if err := model.Create(client.Context(), &payments.TenantProductGrant{TenantID: acme.ID, PaymentProductID: granted.ID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	pay(payments.CollectSourcePlatform, granted.ID)
	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(ctx)
	if err != nil || account.Balance != 1000 {
		t.Fatalf("balance = %d, %v, want the platform-collected 1000", account.Balance, err)
	}
	owner.Get(acmeURL+"/admin/wallet").AssertOK().AssertProp("can_top_up", true)
}

func TestAnIdempotencyKeyIsRefusedForADifferentPayment(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	collect := func(amount int) map[string]any {
		return map[string]any{"source": "local", "source_id": product.ID, "amount": amount, "user_id": "u1"}
	}
	as := client.WithHeader("Idempotency-Key", "same")
	as.PostJSON("/api/public/v1/payments/collect", collect(10)).AssertOK()
	as.PostJSON("/api/public/v1/payments/collect", collect(10)).AssertOK()
	as.PostJSON("/api/public/v1/payments/collect", collect(20)).AssertInvalid("idempotency_key")
	client.AssertDatabaseHas("payments", db.Values{"idempotency_key": "collect:same", "amount": 1000})
}
