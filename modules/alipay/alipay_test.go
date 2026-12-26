package alipay_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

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
	offering := payments.CollectMethod{Source: payments.CollectSourceLocal, SourceID: product.ID, Enabled: true}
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

	// A repeat posts what failed after the payment was marked paid; a close
	// after the payment changes nothing.
	key := fmt.Sprintf("payment:%d:paid", payment.ID)
	if n, err := db.Table("wallet_entries").WhereEq("key", key).Delete(client.Context()); err != nil || n != 1 {
		t.Fatalf("deleted %d entries, %v", n, err)
	}
	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_SUCCESS", "10.00")).AssertOK()
	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_CLOSED", "10.00")).AssertOK().AssertSee("success")
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
	client.AssertDatabaseHas("wallet_entries", db.Values{"key": key})
}

func TestNotificationsThatDontMatchThePaymentAreRefused(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

func TestCredentialParamsServeChecksOutsideProducts(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	in := payments.CreateInput{
		Provider: "alipay", Source: "billing", SourceID: "acme", Amount: 2500, Currency: "cny", IdempotencyKey: "cred-1",
		Params: map[string]string{"callback_url": "https://shop.test/payments/alipay/notify", "return_url": "https://shop.test/billing"},
	}

	if _, _, err := payments.Create(client.Context(), in); err == nil {
		t.Fatal("want an error while Alipay has no credentials")
	}

	in.IdempotencyKey = "cred-2"
	in.Params = map[string]string{
		"callback_url":      "https://shop.test/payments/alipay/notify",
		"return_url":        "https://shop.test/billing",
		"app_id":            appID,
		"private_key":       keys.AppPrivatePEM,
		"alipay_public_key": keys.AlipayPublicPEM,
	}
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
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)

	_, _, err := payments.Create(client.Context(), payments.CreateInput{
		Provider: "alipay", Source: "billing", SourceID: "acme", Amount: 100, Currency: "usd", IdempotencyKey: "usd-1",
		Params: map[string]string{
			"callback_url": "https://shop.test/n",
			"app_id":       appID,
			"private_key":  keys.AppPrivatePEM,
		},
	})
	if err == nil || !strings.Contains(err.Error(), "only CNY") {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderIsRegisteredForCollectOnly(t *testing.T) {
	t.Parallel()
	p := module.PaymentProviderNamed("alipay")
	if p == nil || p.Checkout == nil || p.Notify == nil || p.Query == nil || p.Refund == nil || p.Reconcile == nil || p.AmountScale != 100 {
		t.Fatalf("provider = %+v", p)
	}
	if !slices.Contains(p.Capabilities, "refund") || !slices.Contains(p.Capabilities, "reconcile") || !payments.CanRefundThrough("alipay") {
		t.Fatalf("capabilities = %v", p.Capabilities)
	}
	for _, c := range p.Capabilities {
		if c == payments.DirectionPayout {
			t.Fatal("alipay must not claim payout")
		}
	}
	legacy := p.MapCredential(map[string]string{"merchant_sn": "app", "api_secret": "key", "alipay_public_key": "pub"})
	if legacy["app_id"] != "app" || legacy["private_key"] != "key" || legacy["alipay_public_key"] != "pub" {
		t.Fatalf("legacy mapped = %v", legacy)
	}
	got := p.MapCredential(map[string]string{"app_id": "app2", "private_key": "key2", "platform_public_key": "pub2"})
	if got["app_id"] != "app2" || got["private_key"] != "key2" || got["alipay_public_key"] != "pub2" {
		t.Fatalf("mapped = %v", got)
	}
}

func TestRefundGoesThroughAlipayWithThePaymentCredential(t *testing.T) {
	t.Parallel()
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

// paidWithPendingRefund pays a 10 yuan payment and starts a refund of amount
// fen that Alipay has accepted but not yet paid out (fund_change N).
func paidWithPendingRefund(t *testing.T, client *laraveltest.Client, keys alipaytest.Keys, amount int64) (payments.Payment, payments.Refund) {
	t.Helper()
	product := seedProduct(t, client, keys, "qr")
	httpclienttest.New(client).Respond("openapi.alipay.com/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		form, _ := url.ParseQuery(string(req.Body))
		node := map[string]any{"code": "10000", "msg": "Success"}
		switch form.Get("method") {
		case "alipay.trade.refund":
			node["trade_no"], node["fund_change"] = "2024", "N"
		default:
			node["qr_code"] = "https://qr.alipay.com/bax0001"
		}
		return httpclienttest.Text(string(keys.Response(form.Get("method"), node)))
	}))
	collect(t, client, product)
	payment := pendingPayment(t, client)
	client.NewBrowser().Post("/payments/alipay/notify", notification(keys, payment, "TRADE_SUCCESS", "10.00")).AssertOK()
	refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID, Amount: amount})
	if err != nil {
		t.Fatal(err)
	}
	if refund.Status != payments.RefundPending || refund.ProviderRef == nil {
		t.Fatalf("refund = %+v", refund)
	}
	return payment, refund
}

// refundNotification is the trade notification Alipay sends once a refund has
// gone through: it names the refund request in out_biz_no.
func refundNotification(keys alipaytest.Keys, payment payments.Payment, refund payments.Refund, status, refunded string) url.Values {
	return keys.Notification(map[string]string{
		"app_id": appID, "out_trade_no": *payment.ProviderRef, "trade_no": "2024120822001", "trade_status": status,
		"total_amount": "10.00", "refund_fee": refunded, "gmt_refund": "2026-12-08 09:00:00",
		"out_biz_no": *refund.ProviderRef, "seller_id": "2088000000000001", "notify_id": "n2",
	})
}

func TestRefundNotificationSettlesAPendingRefund(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	payment, refund := paidWithPendingRefund(t, client, keys, 400)

	client.NewBrowser().Post("/payments/alipay/notify", refundNotification(keys, payment, refund, "TRADE_SUCCESS", "4.00")).
		AssertOK().AssertSee("success")
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundSucceeded})
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})

	// Alipay retries until it is answered; a repeat changes nothing.
	client.NewBrowser().Post("/payments/alipay/notify", refundNotification(keys, payment, refund, "TRADE_SUCCESS", "4.00")).AssertOK()
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundSucceeded})
}

func TestFullRefundNotificationClosesTheTradeWithoutFailingThePayment(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	payment, refund := paidWithPendingRefund(t, client, keys, 1000)

	client.NewBrowser().Post("/payments/alipay/notify", refundNotification(keys, payment, refund, "TRADE_CLOSED", "10.00")).AssertOK()

	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundSucceeded})
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "refunded"})
}

func TestRefundNotificationNeedsAValidSignatureAndAKnownRefund(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	payment, refund := paidWithPendingRefund(t, client, keys, 400)

	forged := refundNotification(keys, payment, refund, "TRADE_SUCCESS", "4.00")
	forged.Set("out_biz_no", "R999-"+*payment.ProviderRef)
	client.NewBrowser().Post("/payments/alipay/notify", forged).AssertStatus(http.StatusBadRequest)

	// A refund we did not make is acknowledged so Alipay stops, and nothing changes.
	unknown := keys.Notification(map[string]string{
		"app_id": appID, "out_trade_no": *payment.ProviderRef, "trade_status": "TRADE_SUCCESS", "total_amount": "10.00",
		"refund_fee": "4.00", "gmt_refund": "2026-12-08 09:00:00", "out_biz_no": "R999-" + *payment.ProviderRef,
	})
	client.NewBrowser().Post("/payments/alipay/notify", unknown).AssertOK()

	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundPending})
}

func TestStatementReadsTheDownloadedBusinessBill(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	archive := alipaytest.BillArchive(
		map[string]string{
			"支付宝交易号": "2024", "商户订单号": "P7T1", "业务类型": "交易", "订单金额": "10.00", "服务费": "0.06",
		},
		map[string]string{
			"支付宝交易号": "2024", "商户订单号": "P7T1", "业务类型": "退款", "订单金额": "-4.00", "退款批次号/请求号": "R3-P7T1",
		},
		map[string]string{"支付宝交易号": "2025", "商户订单号": "", "业务类型": "其它", "订单金额": "1.00"},
	)
	var biz string
	fake := httpclienttest.New(client).
		Respond("openapi.alipay.com/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			form, _ := url.ParseQuery(string(req.Body))
			biz = form.Get("biz_content")
			return httpclienttest.Text(string(keys.Response(form.Get("method"), map[string]any{
				"code": "10000", "msg": "Success",
				"bill_download_url": "https://dwbillcenter.alipay.com/downloadBillFile.resource?bizType=trade&token=x",
			})))
		})).
		Respond("dwbillcenter.alipay.com/*", httpclienttest.Status(200).WithBody(archive))
	params := map[string]string{"app_id": appID, "private_key": keys.AppPrivatePEM, "alipay_public_key": keys.AlipayPublicPEM}
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))

	items, err := payments.Statement(client.Context(), "alipay", module.PaymentReconcile{From: day, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	want := []module.PaymentReconcileItem{
		{Kind: "collect", ProviderRef: "P7T1", MerchantSn: "P7T1", Status: "paid", Amount: 1000, Fee: 6, Currency: "cny"},
		{Kind: "refund", ProviderRef: "R3-P7T1", MerchantSn: "P7T1", Status: "refunded", Amount: 400, Currency: "cny"},
	}
	if !slices.Equal(items, want) {
		t.Fatalf("items = %+v", items)
	}
	if !strings.Contains(biz, `"bill_date":"2026-12-07"`) || !strings.Contains(biz, `"bill_type":"trade"`) {
		t.Fatalf("biz_content = %s", biz)
	}
	sent := fake.Sent()
	form, _ := url.ParseQuery(string(sent[0].Body))
	if form.Get("method") != "alipay.data.dataservice.bill.downloadurl.query" {
		t.Fatalf("method = %s", form.Get("method"))
	}
	if err := keys.VerifyRequest(form); err != nil {
		t.Fatal(err)
	}
}

func TestStatementOfADayWithoutOneIsEmpty(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := alipaytest.NewKeys(t)
	httpclienttest.New(client).Respond("openapi.alipay.com/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		form, _ := url.ParseQuery(string(req.Body))
		return httpclienttest.Text(string(keys.Response(form.Get("method"), map[string]any{
			"code": "40004", "msg": "Business Failed", "sub_code": "isp.bill_not_exist", "sub_msg": "bill not exist",
		})))
	}))
	params := map[string]string{"app_id": appID, "private_key": keys.AppPrivatePEM, "alipay_public_key": keys.AlipayPublicPEM}

	items, err := payments.Statement(client.Context(), "alipay", module.PaymentReconcile{
		From: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), Params: params,
	})
	if err != nil || len(items) != 0 {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}
