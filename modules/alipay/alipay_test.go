package alipay_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/module"
	"app/modules/payments"
	"app/tests"
	"plugins/alipay/alipaytest"
)

const appID = "2021000000000001"

// seedProduct stores an Alipay credential, a CNY collect product on it with
// the given pay method, and a public offering, as an admin would through the
// payments pages.
func seedProduct(t *testing.T, client *laraveltest.Client, keys alipaytest.Keys, method string) payments.Product {
	t.Helper()
	sealed, err := payments.SealConfig(client.Context(), payments.CredentialConfig{
		"merchant_sn": appID, "api_secret": keys.AppPrivatePEM, "alipay_public_key": keys.AlipayPublicPEM,
	})
	if err != nil {
		t.Fatal(err)
	}
	cred := payments.Credential{Name: "Alipay", Provider: "alipay", Currency: "CNY", Config: sealed, Status: payments.CredentialActive}
	if err := model.Create(client.Context(), &cred); err != nil {
		t.Fatal(err)
	}
	product := payments.Product{
		Name: "Alipay " + method, Provider: "alipay", CredentialID: cred.ID, Direction: payments.DirectionCollect,
		Currency: "CNY", PayMethod: method, ScopeUse: payments.ScopeBoth, AmountScale: 100, Status: payments.ProductActive,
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

func collect(t *testing.T, client *laraveltest.Client, product payments.Product) map[string]any {
	t.Helper()
	return client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "u1",
	}).AssertOK().JSON[map[string]any]()
}

func pendingPayment(t *testing.T, client *laraveltest.Client) payments.Payment {
	t.Helper()
	payment, err := model.Query[payments.Payment]().Where("provider", "=", "alipay").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if payment.ProviderRef == nil {
		t.Fatal("payment has no provider_ref")
	}
	return payment
}

// fakePrecreate plays Alipay's gateway: precreate returns a QR code, query
// reports the trade paid in full.
func fakePrecreate(client *laraveltest.Client, keys alipaytest.Keys) *httpclienttest.Fake {
	return httpclienttest.New(client).Respond("openapi.alipay.com/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		form, _ := url.ParseQuery(string(req.Body))
		method := form.Get("method")
		node := map[string]any{"code": "10000", "msg": "Success"}
		if method == "alipay.trade.query" {
			var biz struct {
				OutTradeNo string `json:"out_trade_no"`
			}
			_ = json.Unmarshal([]byte(form.Get("biz_content")), &biz)
			node["out_trade_no"], node["trade_no"] = biz.OutTradeNo, "2024"
			node["trade_status"], node["total_amount"] = "TRADE_SUCCESS", "10.00"
		} else {
			node["qr_code"] = "https://qr.alipay.com/bax0001"
		}
		return httpclienttest.Text(string(keys.Response(method, node)))
	}))
}

func notification(keys alipaytest.Keys, payment payments.Payment, status, total string) url.Values {
	return keys.Notification(map[string]string{
		"app_id": appID, "out_trade_no": *payment.ProviderRef, "trade_no": "2024120822001", "trade_status": status,
		"total_amount": total, "seller_id": "2088000000000001", "notify_id": "n1",
	})
}

func TestPublicCollectReturnsASignedPageURL(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "page")
	fake := httpclienttest.New(client)

	res := collect(t, client, product)

	fake.AssertNothingSent()
	if res["kind"] != "redirect" {
		t.Fatalf("collect = %#v", res)
	}
	u, err := url.Parse(res["url"].(string))
	if err != nil || u.Host != "openapi.alipay.com" {
		t.Fatalf("url = %v (%v)", res["url"], err)
	}
	q := u.Query()
	if q.Get("method") != "alipay.trade.page.pay" || q.Get("app_id") != appID ||
		!strings.HasSuffix(q.Get("notify_url"), "/payments/alipay/notify") ||
		!strings.Contains(q.Get("biz_content"), `"total_amount":"10.00"`) {
		t.Fatalf("query = %v", q)
	}
	if err := keys.VerifyRequest(q); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("payments", db.Values{"provider": "alipay", "status": "pending", "amount": int64(1000), "currency": "cny"})
	payment := pendingPayment(t, client)
	if !strings.Contains(q.Get("biz_content"), `"out_trade_no":"`+*payment.ProviderRef+`"`) {
		t.Fatalf("biz_content = %s, ref = %s", q.Get("biz_content"), *payment.ProviderRef)
	}
}

func TestPublicCollectWithQRPrecreatesTheTrade(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "qr")
	fake := fakePrecreate(client, keys)

	res := collect(t, client, product)

	if res["kind"] != "qrcode" || res["qrcode"] != "https://qr.alipay.com/bax0001" {
		t.Fatalf("collect = %#v", res)
	}
	sent := fake.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d requests", len(sent))
	}
	form, _ := url.ParseQuery(string(sent[0].Body))
	if form.Get("method") != "alipay.trade.precreate" || form.Get("app_id") != appID {
		t.Fatalf("form = %v", form)
	}
	if err := keys.VerifyRequest(form); err != nil {
		t.Fatal(err)
	}
}

func TestSignedNotificationMarksThePaymentPaid(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "qr")
	fakePrecreate(client, keys)
	collect(t, client, product)
	payment := pendingPayment(t, client)

	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_SUCCESS", "10.00")).
		AssertOK().AssertSee("success")

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
	paid, err := model.Find[payments.Payment](client.Context(), payment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paid.Meta()["trade_no"] != "2024120822001" {
		t.Fatalf("metadata = %s", paid.Metadata)
	}

	// Alipay repeats until it hears "success"; a repeat, or a close after the
	// payment, changes nothing.
	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_SUCCESS", "10.00")).AssertOK()
	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_CLOSED", "10.00")).AssertOK().AssertSee("success")
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
}

func TestNotificationsThatDontMatchThePaymentAreRefused(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "qr")
	fakePrecreate(client, keys)
	collect(t, client, product)
	payment := pendingPayment(t, client)

	// Signed by Alipay, but for a smaller amount than we asked for.
	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_SUCCESS", "0.01")).
		AssertStatus(http.StatusBadRequest)

	// Amount edited after signing.
	forged := notification(keys, payment, "TRADE_SUCCESS", "10.00")
	forged.Set("total_amount", "9999.00")
	client.NewBrowser().Post("/payments/alipay/notify", forged).AssertStatus(http.StatusBadRequest)

	// Unsigned.
	unsigned := notification(keys, payment, "TRADE_SUCCESS", "10.00")
	unsigned.Del("sign")
	client.NewBrowser().Post("/payments/alipay/notify", unsigned).AssertStatus(http.StatusBadRequest)

	// Signed, but for another app.
	other := keys.Notification(map[string]string{
		"app_id": "2021999999999999", "out_trade_no": *payment.ProviderRef, "trade_status": "TRADE_SUCCESS", "total_amount": "10.00",
	})
	client.NewBrowser().Post("/payments/alipay/notify", other).AssertStatus(http.StatusBadRequest)

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "pending"})
}

func TestClosedTradeMarksThePaymentFailed(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "qr")
	fakePrecreate(client, keys)
	collect(t, client, product)
	payment := pendingPayment(t, client)

	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_CLOSED", "10.00")).AssertOK()

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "failed"})
}

func TestWaitingBuyerKeepsThePaymentPending(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "qr")
	fakePrecreate(client, keys)
	collect(t, client, product)
	payment := pendingPayment(t, client)

	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "WAIT_BUYER_PAY", "10.00")).AssertOK()

	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "pending"})
}

func TestQueryReadsTheTradeWithTheProductCredential(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "qr")
	fake := fakePrecreate(client, keys)
	collect(t, client, product)
	payment := pendingPayment(t, client)

	got, err := payments.Query(client.Context(), "alipay", module.PaymentQuery{PaymentID: payment.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paid" || got.Amount != 1000 || got.Raw["trade_no"] != "2024" || got.ProviderRef != *payment.ProviderRef {
		t.Fatalf("query = %+v", got)
	}
	last := fake.Sent()[len(fake.Sent())-1]
	form, _ := url.ParseQuery(string(last.Body))
	if form.Get("method") != "alipay.trade.query" || form.Get("app_id") != appID {
		t.Fatalf("form = %v", form)
	}
}

func TestEnvCredentialsServeChecksOutsideProducts(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	in := payments.CreateInput{
		Provider: "alipay", Source: "billing", SourceID: "acme", Amount: 2500, Currency: "cny", IdempotencyKey: "env-1",
		Params: map[string]string{"callback_url": "https://shop.test/payments/alipay/notify", "return_url": "https://shop.test/billing"},
	}

	if _, _, err := payments.Create(client.Context(), in); err == nil {
		t.Fatal("want an error while Alipay has no credentials")
	}

	t.Setenv("ALIPAY_APP_ID", appID)
	t.Setenv("ALIPAY_PRIVATE_KEY", strings.ReplaceAll(keys.AppPrivatePEM, "\n", `\n`))
	t.Setenv("ALIPAY_PUBLIC_KEY", strings.ReplaceAll(keys.AlipayPublicPEM, "\n", `\n`))
	in.IdempotencyKey = "env-2"
	payment, result, err := payments.Create(client.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind != payments.CheckoutRedirect || !strings.HasPrefix(result.URL, "https://openapi.alipay.com/gateway.do?") || payment.Amount != 2500 {
		t.Fatalf("result = %+v payment = %+v", result, payment)
	}
	u, _ := url.Parse(result.URL)
	if err := keys.VerifyRequest(u.Query()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u.Query().Get("biz_content"), `"total_amount":"25.00"`) || u.Query().Get("return_url") != "https://shop.test/billing" {
		t.Fatalf("query = %v", u.Query())
	}
}

func TestOnlyCNYIsAccepted(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	t.Setenv("ALIPAY_APP_ID", appID)
	t.Setenv("ALIPAY_PRIVATE_KEY", strings.ReplaceAll(alipaytest.NewKeys(t).AppPrivatePEM, "\n", `\n`))

	_, _, err := payments.Create(client.Context(), payments.CreateInput{
		Provider: "alipay", Source: "billing", SourceID: "acme", Amount: 100, Currency: "usd", IdempotencyKey: "usd-1",
		Params: map[string]string{"callback_url": "https://shop.test/n"},
	})
	if err == nil || !strings.Contains(err.Error(), "only CNY") {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderIsRegisteredForCollectOnly(t *testing.T) {
	p := module.PaymentProviderNamed("alipay")
	if p == nil || p.Checkout == nil || p.Notify == nil || p.Query == nil || p.Refund == nil || p.AmountScale != 100 {
		t.Fatalf("provider = %+v", p)
	}
	if !slices.Contains(p.Capabilities, "refund") || !payments.CanRefundThrough("alipay") {
		t.Fatalf("capabilities = %v", p.Capabilities)
	}
	for _, c := range p.Capabilities {
		if c == payments.DirectionPayout {
			t.Fatal("alipay must not claim payout")
		}
	}
	got := p.MapCredential(map[string]string{"merchant_sn": "app", "api_secret": "key", "alipay_public_key": "pub"})
	if got["app_id"] != "app" || got["private_key"] != "key" || got["alipay_public_key"] != "pub" || got["merchant_sn"] != "" {
		t.Fatalf("mapped = %v", got)
	}
}

func TestRefundGoesThroughAlipayWithThePaymentCredential(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	product := seedProduct(t, client, keys, "qr")
	fake := httpclienttest.New(client).Respond("openapi.alipay.com/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		form, _ := url.ParseQuery(string(req.Body))
		node := map[string]any{"code": "10000", "msg": "Success"}
		switch form.Get("method") {
		case "alipay.trade.refund":
			node["trade_no"], node["fund_change"] = "2024", "Y"
		default:
			node["qr_code"] = "https://qr.alipay.com/bax0001"
		}
		return httpclienttest.Text(string(keys.Response(form.Get("method"), node)))
	}))
	collect(t, client, product)
	payment := pendingPayment(t, client)
	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_SUCCESS", "10.00")).AssertOK()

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
	form, _ := url.ParseQuery(string(last.Body))
	if form.Get("method") != "alipay.trade.refund" || form.Get("app_id") != appID {
		t.Fatalf("form = %v", form)
	}
	if err := keys.VerifyRequest(form); err != nil {
		t.Fatal(err)
	}
	biz := form.Get("biz_content")
	if !strings.Contains(biz, `"refund_amount":"4.00"`) || !strings.Contains(biz, `"out_trade_no":"`+*payment.ProviderRef+`"`) {
		t.Fatalf("biz_content = %s", biz)
	}

	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "refunded"})
}
