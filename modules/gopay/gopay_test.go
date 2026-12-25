package gopay_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
	"app/tests"
	"plugins/gopay/apple"
	"plugins/gopay/paypal"
)

func TestProvidersRegistered(t *testing.T) {
	t.Parallel()
	tests.Seeded(t, "admin@example.com")
	paypal := module.PaymentProviderNamed("paypal")
	if paypal == nil || paypal.Checkout == nil || paypal.Notify == nil || paypal.Refund == nil {
		t.Fatalf("paypal provider=%v", paypal)
	}
	if paypal.AmountScale != 100 {
		t.Fatalf("paypal scale=%d", paypal.AmountScale)
	}
	apple := module.PaymentProviderNamed("apple")
	if apple == nil || apple.Checkout == nil || apple.Notify == nil {
		t.Fatalf("apple provider=%v", apple)
	}
}

// seedProduct adds an offered USD collect product on a credential.
func seedProduct(t *testing.T, client *laraveltest.Client, provider, params string, config payments.CredentialConfig) payments.Product {
	t.Helper()
	return seedProductIn(t, client.Context(), provider, params, config)
}

func seedProductIn(t *testing.T, ctx context.Context, provider, params string, config payments.CredentialConfig) payments.Product {
	t.Helper()
	sealed, err := payments.SealConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{Name: provider, Provider: provider, Currency: "USD", Config: sealed, Status: payments.CredentialActive}
	if err := model.Create(ctx, &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: provider, Provider: provider, CredentialID: cred.ID, Direction: payments.DirectionCollect,
		Currency: "USD", ScopeUse: payments.ScopeBoth, AmountScale: 100, Status: payments.ProductActive, Params: params,
	}
	if err := model.Create(ctx, &product); err != nil {
		t.Fatal(err)
	}
	return product
}

func collect(t *testing.T, client *laraveltest.Client, product payments.Product, key string) payments.Payment {
	t.Helper()
	payment, _, err := payments.CollectWithProduct(client.Context(), product.ID, payments.CreateInput{
		Source: "collect", SourceID: "u1", Amount: 10, IdempotencyKey: key,
	})
	if err != nil {
		t.Fatal(err)
	}
	return payment
}

func TestAReceiptPaysForOnePaymentOfItsProduct(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	fake := httpclienttest.New(client)
	real := apple.RoundTripper
	apple.RoundTripper = fake.Transport(real)
	t.Cleanup(func() { apple.RoundTripper = real })
	receipt := func(status int, product string) map[string]any {
		return map[string]any{"status": status, "receipt": map[string]any{
			"bundle_id": "com.example.app",
			"in_app":    []any{map[string]any{"product_id": product, "transaction_id": "tx-" + product}},
		}}
	}
	fake.Respond("apple.test/verify", httpclienttest.NewSequence(
		httpclienttest.JSON(receipt(21002, "gold")),
		httpclienttest.JSON(receipt(0, "cheap")),
		httpclienttest.JSON(receipt(0, "gold")),
		httpclienttest.JSON(receipt(0, "gold")),
		httpclienttest.JSON(receipt(0, "gold")),
	))
	config := payments.CredentialConfig{"api_secret": "sekrit", "app_id": "com.example.app", "gateway": "https://apple.test/verify"}
	if _, _, err := payments.CollectWithProduct(client.Context(), seedProduct(t, client, "apple", "", config).ID, payments.CreateInput{
		Source: "collect", SourceID: "u1", Amount: 10, IdempotencyKey: "no-product",
	}); err == nil {
		t.Fatal("a product that names no App Store product can't be checked, want an error")
	}
	product := seedProduct(t, client, "apple", `{"product_id":"gold"}`, config)
	first, second := collect(t, client, product, "a-1"), collect(t, client, product, "a-2")
	post := func(p payments.Payment) *webtest.Response {
		return client.NewBrowser().PostJSON("/payments/apple/notify", map[string]any{
			"payment_id": p.ID, "receipt": "r", "product_id": "cheap",
		})
	}
	want := func(p payments.Payment, status string) {
		t.Helper()
		client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": status})
	}

	post(first).AssertStatus(http.StatusBadRequest) // a refused receipt fails nobody's payment
	want(first, payments.StatusPending)
	post(first).AssertStatus(http.StatusBadRequest) // a cheaper product
	want(first, payments.StatusPending)
	post(first).AssertOK()
	client.AssertDatabaseHas("payments", db.Values{"id": first.ID, "status": "paid", "provider_ref": "tx-gold"})
	post(second).AssertStatus(http.StatusBadRequest) // the same purchase again
	want(second, payments.StatusPending)
	post(first).AssertOK() // the app retries
}

func TestReconcileCapturesAnApprovedPayPalOrderAndItCanBeRefunded(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	fake := httpclienttest.New(client)
	real := paypal.RoundTripper
	paypal.RoundTripper = fake.Transport(real)
	t.Cleanup(func() { paypal.RoundTripper = real })
	unit := map[string]any{"amount": map[string]any{"currency_code": "USD", "value": "10.00"}}
	captured := map[string]any{"id": "ORDER-1", "status": "COMPLETED", "purchase_units": []any{map[string]any{
		"amount": unit["amount"],
		"payments": map[string]any{"captures": []any{
			map[string]any{"id": "CAP-1", "status": "COMPLETED", "amount": unit["amount"]},
		}},
	}}}
	created := map[string]any{"id": "ORDER-1", "status": "CREATED", "links": []any{map[string]any{"rel": "approve", "href": "https://paypal.test/approve"}}}
	fake.Respond("paypal.test/v1/oauth2/token", httpclienttest.JSON(map[string]any{"access_token": "t", "expires_in": 3600})).
		Respond("paypal.test/v2/checkout/orders", httpclienttest.JSON(created).WithStatus(http.StatusCreated)).
		Respond("paypal.test/v2/checkout/orders/ORDER-1/capture", httpclienttest.JSON(captured).WithStatus(http.StatusCreated)).
		Respond("paypal.test/v2/checkout/orders/ORDER-1", httpclienttest.NewSequence(
			httpclienttest.JSON(map[string]any{"id": "ORDER-1", "status": "APPROVED", "purchase_units": []any{unit}}),
			httpclienttest.JSON(captured),
		)).
		Respond("paypal.test/v2/payments/captures/CAP-1/refund", httpclienttest.JSON(map[string]any{"id": "REF-1", "status": "COMPLETED"}).WithStatus(http.StatusCreated))
	product := seedProduct(t, client, "paypal", "", payments.CredentialConfig{
		"client_id": "id", "api_secret": "sekrit", "webhook_id": "wh", "gateway": "https://paypal.test",
	})
	payment := collect(t, client, product, "pp-1")

	// Another workspace's order reaches this host's webhook: left to that workspace.
	client.NewBrowser().PostJSON("/payments/paypal/notify", map[string]any{
		"event_type": "CHECKOUT.ORDER.APPROVED",
		"resource":   map[string]any{"id": "ORDER-9", "purchase_units": []any{map[string]any{"custom_id": strconv.FormatInt(payment.ID, 10)}}},
	}).AssertOK()
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "pending"})

	res, err := payments.ReconcilePending(client.Context(), 0, 10)
	if err != nil || res.Updated != 1 {
		t.Fatalf("reconcile = %+v, %v", res, err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})

	refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID})
	if err != nil {
		t.Fatal(err)
	}
	if refund.ProviderRef == nil || *refund.ProviderRef != "REF-1" {
		t.Fatalf("refund = %+v", refund)
	}
	// What makes PayPal treat a repeat as the same refund.
	last := fake.Sent()[len(fake.Sent())-1]
	if id := last.Header.Get("PayPal-Request-Id"); id != "refund-"+strconv.FormatInt(refund.ID, 10)+"-CAP-1" {
		t.Fatalf("request id = %q", id)
	}
}

func TestAReceiptPaysOnceAcrossWorkspaces(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	fake := httpclienttest.New(client)
	real := apple.RoundTripper
	apple.RoundTripper = fake.Transport(real)
	t.Cleanup(func() { apple.RoundTripper = real })
	fake.Respond("apple.test/verify", httpclienttest.JSON(map[string]any{"status": 0, "receipt": map[string]any{
		"bundle_id": "com.example.app",
		"in_app":    []any{map[string]any{"product_id": "gold", "transaction_id": "tx-1"}},
	}}))
	acme := tests.ProvisionAcme(t, client)
	tenant, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	// Another workspace on the same app already used the purchase.
	if err := db.Table("apple_transactions").Insert(tenancy.Platform(client.Context()), db.Values{
		"transaction_id": "tx-1", "owner": "other:1", "created_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	product := seedProductIn(t, tenant, "apple", `{"product_id":"gold"}`, payments.CredentialConfig{
		"api_secret": "sekrit", "app_id": "com.example.app", "gateway": "https://apple.test/verify",
	})
	payment, _, err := payments.CollectWithProduct(tenant, product.ID, payments.CreateInput{
		Source: "collect", SourceID: "u1", Amount: 10, IdempotencyKey: "x-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	client.NewBrowser().PostJSON(tests.AcmeURL+"/payments/apple/notify", map[string]any{"payment_id": payment.ID, "receipt": "r"}).
		AssertStatus(http.StatusBadRequest)
	if payment, err = model.Find[payments.Payment](tenant, payment.ID); err != nil || payment.Status != payments.StatusPending {
		t.Fatalf("payment = %+v, %v", payment, err)
	}
}
