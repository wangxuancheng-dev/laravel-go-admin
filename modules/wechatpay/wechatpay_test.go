package wechatpay_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/module"
	"app/modules/payments"
	"app/tests"
	"plugins/wechatpay/wechatpaytest"
)

const mchID = "1900000109"

// seedProduct stores a WeChat Pay credential, a CNY collect product on it and
// a public offering, as an admin would through the payments pages.
func seedProduct(t *testing.T, client *laraveltest.Client, keys wechatpaytest.Keys, mch string) payments.Product {
	t.Helper()
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{
		"merchant_sn": mch, "api_secret": wechatpaytest.APIV3Key,
		"app_id": "wx123", "serial_no": wechatpaytest.SerialNo,
		"private_key": keys.MerchantPrivatePEM, "platform_public_key": keys.PlatformPublicPEM,
		"platform_public_key_id": wechatpaytest.PlatformKeyID,
	})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{Name: "WeChat", Provider: "wechatpay", Currency: "CNY", Config: sealed, Status: payments.CredentialActive}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: "WeChat QR", Provider: "wechatpay", CredentialID: cred.ID, Direction: payments.DirectionCollect,
		Currency: "CNY", PayMethod: "native", ScopeUse: payments.ScopeBoth, AmountScale: 100, Status: payments.ProductActive,
	}
	if err := model.Create(client.Context(), &product); err != nil {
		t.Fatal(err)
	}
	offering := payments.Offering{Source: payments.OfferingSourceLocal, SourceID: product.ID, Enabled: true}
	if err := model.Create(client.Context(), &offering); err != nil {
		t.Fatal(err)
	}
	return product
}

func fakeWeChat(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).Respond("api.mch.weixin.qq.com/v3/pay/transactions/native",
		httpclienttest.JSON(map[string]any{"code_url": "weixin://wxpay/bizpayurl?pr=abc"}))
}

// collect pays 10 yuan through the product and returns the pending payment.
func collect(t *testing.T, client *laraveltest.Client, product payments.Product) payments.Payment {
	t.Helper()
	res := client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "u1",
	}).AssertOK().JSON[map[string]any]()
	if res["kind"] != "qrcode" || res["qrcode"] != "weixin://wxpay/bizpayurl?pr=abc" {
		t.Fatalf("collect = %#v", res)
	}
	payment, err := model.Query[payments.Payment]().Where("provider", "=", "wechatpay").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return payment
}

// deliver posts a signed notification for tx, encrypted with apiV3Key, as WeChat would.
func deliver(t *testing.T, client *laraveltest.Client, keys wechatpaytest.Keys, apiV3Key string, tx map[string]any) *webtest.Response {
	t.Helper()
	body, header := keys.Notification(apiV3Key, tx)
	browser := client.NewBrowser()
	for k := range header {
		browser = browser.WithHeader(k, header.Get(k))
	}
	return browser.PostBody("/payments/wechatpay/notify", "application/json", body)
}

func TestPublicCollectCreatesANativeOrderWithTheProductCredential(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fake := fakeWeChat(client)

	payment := collect(t, client, product)

	client.AssertDatabaseHas("payments", db.Values{
		"provider": "wechatpay", "status": "pending", "amount": int64(1000), "currency": "cny",
	})
	if payment.ProviderRef == nil || !strings.HasPrefix(*payment.ProviderRef, "P") {
		t.Fatalf("provider_ref = %v", payment.ProviderRef)
	}
	sent := fake.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d requests", len(sent))
	}
	if err := keys.VerifyRequest(sent[0].Header.Get("Authorization"), "POST", "/v3/pay/transactions/native", sent[0].Body); err != nil {
		t.Fatal(err)
	}
	body := sent[0].Data()
	amount, _ := body["amount"].(map[string]any)
	if body["mchid"] != mchID || body["appid"] != "wx123" || body["out_trade_no"] != *payment.ProviderRef ||
		amount["total"] != float64(1000) || amount["currency"] != "CNY" ||
		!strings.HasSuffix(body["notify_url"].(string), "/payments/wechatpay/notify") {
		t.Fatalf("body = %v", body)
	}
}

func TestSignedNotificationMarksThePaymentPaid(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fakeWeChat(client)
	payment := collect(t, client, product)

	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 1000, "currency": "CNY"},
	}).AssertOK().AssertSee("SUCCESS")

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
	paid, err := model.Find[payments.Payment](client.Context(), payment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paid.Meta()["transaction_id"] != "420000" {
		t.Fatalf("metadata = %s", paid.Metadata)
	}

	// WeChat retries until it is answered; a repeat changes nothing.
	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 1000, "currency": "CNY"},
	}).AssertOK()
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
}

func TestNotificationsThatDontMatchThePaymentAreRefused(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fakeWeChat(client)
	payment := collect(t, client, product)

	paid := func(mch string, total int) map[string]any {
		return map[string]any{
			"mchid": mch, "out_trade_no": *payment.ProviderRef, "trade_state": "SUCCESS",
			"amount": map[string]any{"total": total, "payer_total": total, "currency": "CNY"},
		}
	}

	deliver(t, client, keys, wechatpaytest.APIV3Key, paid(mchID, 1)).AssertStatus(http.StatusBadRequest)
	deliver(t, client, keys, wechatpaytest.APIV3Key, paid("1900009999", 1000)).AssertStatus(http.StatusBadRequest)
	deliver(t, client, keys, "ffffffffffffffffffffffffffffffff", paid(mchID, 1000)).AssertStatus(http.StatusBadRequest)

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "pending"})
}

func TestUnsignedOrTamperedNotificationsAreRefused(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fakeWeChat(client)
	payment := collect(t, client, product)

	body, header := keys.Notification(wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "currency": "CNY"},
	})
	browser := client.NewBrowser()
	browser.PostBody("/payments/wechatpay/notify", "application/json", body).AssertStatus(http.StatusBadRequest)

	for k := range header {
		browser = browser.WithHeader(k, header.Get(k))
	}
	tampered := append([]byte(nil), body...)
	tampered[len(tampered)-3] ^= 1
	browser.PostBody("/payments/wechatpay/notify", "application/json", tampered).AssertStatus(http.StatusBadRequest)

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "pending"})
}

func TestClosedOrderMarksThePaymentFailed(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fakeWeChat(client)
	payment := collect(t, client, product)

	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "trade_state": "CLOSED",
		"amount": map[string]any{"total": 1000, "currency": "CNY"},
	}).AssertOK()

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "failed"})
}

func TestQueryReadsTheOrderWithTheProductCredential(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fake := fakeWeChat(client).Respond("api.mch.weixin.qq.com/v3/pay/transactions/out-trade-no/*", httpclienttest.JSON(map[string]any{
		"mchid": mchID, "out_trade_no": "x", "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 900, "currency": "CNY"},
	}))
	payment := collect(t, client, product)

	got, err := payments.Query(client.Context(), "wechatpay", module.PaymentQuery{PaymentID: payment.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paid" || got.Amount != 1000 || got.PaidAmount != 900 || got.Raw["transaction_id"] != "420000" {
		t.Fatalf("query = %+v", got)
	}
	last := fake.Sent()[len(fake.Sent())-1]
	if !strings.Contains(last.URL, "/out-trade-no/"+*payment.ProviderRef+"?mchid="+mchID) {
		t.Fatalf("queried %s", last.URL)
	}
}

func TestEnvCredentialsServeChecksOutsideProducts(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	fakeWeChat(client)
	in := payments.CreateInput{
		Provider: "wechatpay", Source: "billing", SourceID: "acme", Amount: 2500, Currency: "cny",
		IdempotencyKey: "env-1", Params: map[string]string{"callback_url": "https://shop.test/payments/wechatpay/notify"},
	}

	if _, _, err := payments.Create(client.Context(), in); err == nil {
		t.Fatal("want an error while WeChat Pay has no credentials")
	}

	t.Setenv("WECHAT_PAY_APP_ID", "wx-env")
	t.Setenv("WECHAT_PAY_MCH_ID", mchID)
	t.Setenv("WECHAT_PAY_SERIAL_NO", wechatpaytest.SerialNo)
	t.Setenv("WECHAT_PAY_PRIVATE_KEY", strings.ReplaceAll(keys.MerchantPrivatePEM, "\n", `\n`))
	t.Setenv("WECHAT_PAY_API_V3_KEY", wechatpaytest.APIV3Key)
	in.IdempotencyKey = "env-2"
	payment, result, err := payments.Create(client.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind != payments.CheckoutQRCode || result.QRCode == "" || payment.Amount != 2500 {
		t.Fatalf("result = %+v payment = %+v", result, payment)
	}
}

func TestOnlyCNYIsAccepted(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	seedProduct(t, client, keys, mchID)
	fake := fakeWeChat(client)

	_, _, err := payments.Create(client.Context(), payments.CreateInput{
		Provider: "wechatpay", Source: "billing", SourceID: "acme", Amount: 100, Currency: "usd", IdempotencyKey: "usd-1",
		Params: map[string]string{"callback_url": "https://shop.test/n"},
	})
	if err == nil || !strings.Contains(err.Error(), "only CNY") {
		t.Fatalf("err = %v", err)
	}
	fake.AssertNothingSent()
}

func TestProviderIsRegisteredForCollectOnly(t *testing.T) {
	p := module.PaymentProviderNamed("wechatpay")
	if p == nil || p.Checkout == nil || p.Notify == nil || p.Query == nil || p.Refund == nil || p.AmountScale != 100 {
		t.Fatalf("provider = %+v", p)
	}
	if !slices.Contains(p.Capabilities, "refund") || !payments.CanRefundThrough("wechatpay") {
		t.Fatalf("capabilities = %v", p.Capabilities)
	}
	for _, c := range p.Capabilities {
		if c == payments.DirectionPayout {
			t.Fatal("wechatpay must not claim payout")
		}
	}
	got := p.MapCredential(map[string]string{"merchant_sn": "m", "api_secret": "s", "gateway": "g", "app_id": "a"})
	if got["mch_id"] != "m" || got["api_v3_key"] != "s" || got["api_base"] != "g" || got["app_id"] != "a" || got["merchant_sn"] != "" {
		t.Fatalf("mapped = %v", got)
	}
}

func TestRefundGoesThroughWeChatWithThePaymentCredential(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fake := fakeWeChat(client).Respond("api.mch.weixin.qq.com/v3/refund/domestic/refunds", httpclienttest.JSON(map[string]any{
		"refund_id": "50000", "status": "SUCCESS",
	}))
	payment := collect(t, client, product)
	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 1000, "currency": "CNY"},
	}).AssertOK()

	refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID, Amount: 400, Reason: "late"})
	if err != nil {
		t.Fatal(err)
	}
	if refund.Mode != payments.RefundModeProvider || refund.Status != payments.RefundSucceeded || refund.ProviderRef == nil ||
		!strings.HasSuffix(*refund.ProviderRef, "-"+*payment.ProviderRef) {
		t.Fatalf("refund = %+v", refund)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})

	last := fake.Sent()[len(fake.Sent())-1]
	if err := keys.VerifyRequest(last.Header.Get("Authorization"), "POST", "/v3/refund/domestic/refunds", last.Body); err != nil {
		t.Fatal(err)
	}
	body := last.Data()
	amount, _ := body["amount"].(map[string]any)
	if body["out_trade_no"] != *payment.ProviderRef || body["out_refund_no"] != *refund.ProviderRef ||
		amount["refund"] != float64(400) || amount["total"] != float64(1000) {
		t.Fatalf("body = %v", body)
	}

	// The rest closes the payment.
	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "refunded"})
}

func TestRefundWeChatRejectsIsKeptAsFailed(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fakeWeChat(client).Respond("api.mch.weixin.qq.com/v3/refund/domestic/refunds",
		httpclienttest.JSON(map[string]any{"code": "NOT_ENOUGH", "message": "balance low"}).WithStatus(403))
	payment := collect(t, client, product)
	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 1000, "currency": "CNY"},
	}).AssertOK()

	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID}); err == nil {
		t.Fatal("want WeChat's rejection")
	}
	client.AssertDatabaseHas("payment_refunds", db.Values{"payment_id": payment.ID, "status": payments.RefundFailed})
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
}
