package feature_test

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/payments"
)

// fakepay is a payment channel that exists only in tests: checkout answers
// with a redirect and records the request; notify trusts the posted form.
const fakePayProvider = "fakepay"

var (
	fakePayMu        sync.Mutex
	fakePayCheckouts = map[int64]module.PaymentCheckout{}
	fakePayOnce      sync.Once
)

func registerFakePay() {
	fakePayOnce.Do(func() {
		module.Register(module.Module{
			Name: "fakepay",
			PaymentProviders: []module.PaymentProvider{{
				Name:        fakePayProvider,
				AmountScale: 100,
				CredentialFields: []module.PaymentCredentialField{
					{Key: "merchant_sn", Label: "Merchant", Required: true},
					{Key: "api_secret", Label: "Secret", Secret: true, Required: true},
					{Key: "gateway", Label: "Gateway", Required: true},
				},
				Checkout: func(_ context.Context, req module.PaymentCheckout) (module.PaymentCheckoutResult, error) {
					fakePayMu.Lock()
					fakePayCheckouts[req.ID] = req
					fakePayMu.Unlock()
					return module.PaymentCheckoutResult{
						Kind:        payments.CheckoutRedirect,
						URL:         "https://pay.test/" + strconv.FormatInt(req.ID, 10),
						ProviderRef: "FP-" + strconv.FormatInt(req.ID, 10),
					}, nil
				},
				Payout: func(_ context.Context, req module.PaymentPayout) (module.PaymentPayoutResult, error) {
					return module.PaymentPayoutResult{
						ProviderRef: "FP-OUT-" + strconv.FormatInt(req.ID, 10),
					}, nil
				},
				Notify: func(r *web.Request) (module.PaymentNotifyResult, error) {
					if err := r.ParseForm(); err != nil {
						return module.PaymentNotifyResult{}, err
					}
					id, _ := strconv.ParseInt(r.PostForm.Get("payment_id"), 10, 64)
					update := module.PaymentUpdate{PaymentID: id, Provider: fakePayProvider, Status: r.PostForm.Get("status")}
					// Like a real channel, report what was paid: the payment's
					// amount unless the test says otherwise.
					if raw, ok := r.PostForm["paid_amount"]; ok {
						update.PaidAmount, _ = strconv.ParseInt(raw[0], 10, 64)
					} else if payment, err := model.Find[payments.Payment](r, id); err == nil {
						update.PaidAmount = payment.Amount
					}
					return module.PaymentNotifyResult{
						Updates:  []module.PaymentUpdate{update},
						Response: web.Text("OK"),
					}, nil
				},
			}},
		})
	})
}

func fakePayCheckout(t *testing.T, paymentID int64) module.PaymentCheckout {
	t.Helper()
	fakePayMu.Lock()
	defer fakePayMu.Unlock()
	req, ok := fakePayCheckouts[paymentID]
	if !ok {
		t.Fatalf("fakepay never started payment %d", paymentID)
	}
	return req
}

// seedFakePayProduct adds a fakepay credential and a VND collect product
// (amounts are scaled by 100) with the given scope to client's database.
func seedFakePayProduct(t *testing.T, client *laraveltest.Client, scope string) payments.Product {
	t.Helper()
	return seedFakePayProductOn(t, client.Context(), scope)
}

// seedFakePayProductOn is seedFakePayProduct on ctx's database.
func seedFakePayProductOn(t *testing.T, ctx context.Context, scope string) payments.Product {
	t.Helper()
	registerFakePay()
	sealed, err := payments.SealConfig(ctx, payments.CredentialConfig{"api_secret": "sekrit"})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{
		Name: "Fake", Provider: fakePayProvider, Currency: "VND",
		Config: sealed, Status: payments.CredentialActive,
	}
	if err := model.Create(ctx, &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: "Fake QR", Provider: fakePayProvider, CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND",
		ScopeUse: scope, AmountScale: 100, Status: payments.ProductActive,
	}
	if err := model.Create(ctx, &product); err != nil {
		t.Fatal(err)
	}
	return product
}

// seedFakePayPayoutProduct adds a fakepay VND payout product (scale 1).
func seedFakePayPayoutProduct(t *testing.T, client *laraveltest.Client) payments.Product {
	t.Helper()
	registerFakePay()
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{"api_secret": "sekrit"})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{
		Name: "Fake payout", Provider: fakePayProvider, Currency: "VND",
		Config: sealed, Status: payments.CredentialActive,
	}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: "Fake bank payout", Provider: fakePayProvider, CredentialID: cred.ID,
		Direction: payments.DirectionPayout, Currency: "VND",
		ScopeUse: payments.ScopeBoth, AmountScale: 1, Status: payments.ProductActive,
	}
	if err := model.Create(client.Context(), &product); err != nil {
		t.Fatal(err)
	}
	return product
}
