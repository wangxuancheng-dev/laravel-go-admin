package payagg_test

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/module"
	modpayagg "app/modules/payagg"
	"app/modules/payments"
	"app/tests"
	payaggplugin "plugins/payagg"
	"plugins/payagg/ocean"
)

func TestPublicCollectUsesProductCredential(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	_, product := seedLocalCollectProduct(t, client)
	offering := payments.CollectMethod{
		Source: payments.CollectSourceLocal, SourceID: product.ID, Enabled: true,
	}
	if err := model.Create(client.Context(), &offering); err != nil {
		t.Fatal(err)
	}

	fakeOceanHTTP(t, client).Respond("ocean.test/*", httpclienttest.JSON(map[string]any{
		"errorCode": "SUCCEED",
		"message":   "ok",
		"data": map[string]any{
			"tradeSn":     "T-1",
			"payDataType": "URL",
			"payData":     "https://pay.example/checkout",
		},
	}))

	res := client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "u1",
	}).AssertOK().JSON[map[string]any]()
	if res["kind"] != "redirect" || res["url"] != "https://pay.example/checkout" {
		t.Fatalf("got %#v", res)
	}
	client.AssertDatabaseHas("payments", db.Values{
		"provider": "ocean", "status": "pending", "amount": int64(100000), "currency": "vnd",
	})
}

func TestOceanNotifyUsesProductCredentialAndRequestDB(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	if p := module.PaymentProviderNamed("ocean"); p == nil || p.Notify == nil {
		t.Fatal("ocean payment provider is not registered")
	}
	_, product := seedLocalCollectProduct(t, client)
	offering := payments.CollectMethod{
		Source: payments.CollectSourceLocal, SourceID: product.ID, Enabled: true,
	}
	if err := model.Create(client.Context(), &offering); err != nil {
		t.Fatal(err)
	}

	fakeOceanHTTP(t, client).Respond("ocean.test/*", httpclienttest.JSON(map[string]any{
		"errorCode": "SUCCEED",
		"message":   "ok",
		"data": map[string]any{
			"tradeSn":     "T-NOTIFY-1",
			"payDataType": "URL",
			"payData":     "https://pay.example/checkout",
		},
	}))

	client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "u1",
	}).AssertOK()

	payment, err := model.Query[payments.Payment]().Where("provider_ref", "=", "T-NOTIFY-1").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	params := map[string]string{
		"merchantTradeSn": "P" + strconv.FormatInt(payment.ID, 10),
		"tradeSn":         "T-NOTIFY-1",
		"status":          "PAID",
		"paidAmount":      "100000",
		"fee":             "0",
	}
	params["sign"] = payaggplugin.SignJustPay(params, "sekrit")

	client.NewBrowser().Post("/payments/ocean/notify", url.Values{
		"merchantTradeSn": {params["merchantTradeSn"]},
		"tradeSn":         {params["tradeSn"]},
		"status":          {params["status"]},
		"paidAmount":      {params["paidAmount"]},
		"fee":             {params["fee"]},
		"sign":            {params["sign"]},
	}).AssertOK()

	client.AssertDatabaseHas("payments", db.Values{
		"id": payment.ID, "status": "paid", "provider": "ocean",
	})
}

func fakeOceanHTTP(t *testing.T, client *laraveltest.Client) *httpclienttest.Fake {
	t.Helper()
	fake := httpclienttest.New(client)
	modpayagg.UseOceanHTTPFake(t, fake)
	return fake
}

func seedLocalCollectProduct(t *testing.T, client *laraveltest.Client) (payments.Credential, payments.Product) {
	t.Helper()
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{
		"merchant_sn": "M-FAKE", "api_secret": "sekrit", "gateway": "https://ocean.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{
		Name: "Ocean fake", Provider: "ocean", Currency: "VND",
		Config: sealed, Status: payments.CredentialActive,
	}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: "QR", Provider: "ocean", CredentialID: cred.ID,
		Direction: payments.DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: payments.ScopeBoth, AmountScale: 10000, Status: payments.ProductActive,
	}
	if err := model.Create(client.Context(), &product); err != nil {
		t.Fatal(err)
	}
	return cred, product
}

func TestOceanHTTPClientIsReplaceable(t *testing.T) {
	ocean.SetHTTPClient(&http.Client{Timeout: time.Second})
	t.Cleanup(func() { ocean.SetHTTPClient(nil) })
	if ocean.HTTPClient.Timeout != time.Second {
		t.Fatal("SetHTTPClient did not stick")
	}
}
