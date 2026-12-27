package wechatpay_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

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
	offering := payments.CollectMethod{Source: payments.CollectSourceLocal, SourceID: product.ID, Enabled: true}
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
	t.Parallel()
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
	t.Parallel()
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

	// A repeat posts what failed after the payment was marked paid.
	key := fmt.Sprintf("payment:%d:paid", payment.ID)
	if n, err := db.Table("wallet_entries").WhereEq("key", key).Delete(client.Context()); err != nil || n != 1 {
		t.Fatalf("deleted %d entries, %v", n, err)
	}
	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 1000, "currency": "CNY"},
	}).AssertOK()
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
	client.AssertDatabaseHas("wallet_entries", db.Values{"key": key})
}

func TestNotificationsThatDontMatchThePaymentAreRefused(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fake := fakeWeChat(client)
	payment := collect(t, client, product)
	fake.Respond("api.mch.weixin.qq.com/v3/pay/transactions/out-trade-no/*", httpclienttest.JSON(map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 900, "currency": "CNY"},
	}))

	got, err := payments.Query(client.Context(), "wechatpay", module.PaymentQuery{PaymentID: payment.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paid" || got.Amount != 1000 || got.PaidAmount != 1000 || got.Raw["transaction_id"] != "420000" {
		t.Fatalf("query = %+v", got)
	}
	// The buyer's coupon paid the rest, so reconciling still settles it.
	if res, err := payments.ReconcilePending(client.Context(), 0, 10); err != nil || res.Updated != 1 {
		t.Fatalf("reconcile = %+v, %v", res, err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
	last := fake.Sent()[len(fake.Sent())-1]
	if !strings.Contains(last.URL, "/out-trade-no/"+*payment.ProviderRef+"?mchid="+mchID) {
		t.Fatalf("queried %s", last.URL)
	}
}

func TestCredentialParamsServeChecksOutsideProducts(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	fakeWeChat(client)
	in := payments.CreateInput{
		Provider: "wechatpay", Source: "billing", SourceID: "acme", Amount: 2500, Currency: "cny",
		IdempotencyKey: "cred-1", Params: map[string]string{"callback_url": "https://shop.test/payments/wechatpay/notify"},
	}

	if _, _, err := payments.Create(client.Context(), in); err == nil {
		t.Fatal("want an error while WeChat Pay has no credentials")
	}

	in.IdempotencyKey = "cred-2"
	in.Params = map[string]string{
		"callback_url": "https://shop.test/payments/wechatpay/notify",
		"app_id":       "wx-env",
		"mch_id":       mchID,
		"serial_no":    wechatpaytest.SerialNo,
		"private_key":  keys.MerchantPrivatePEM,
		"api_v3_key":   wechatpaytest.APIV3Key,
	}
	payment, result, err := payments.Create(client.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind != payments.CheckoutQRCode || result.QRCode == "" || payment.Amount != 2500 {
		t.Fatalf("result = %+v payment = %+v", result, payment)
	}
}

func TestOnlyCNYIsAccepted(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	p := module.PaymentProviderNamed("wechatpay")
	if p == nil || p.Checkout == nil || p.Notify == nil || p.Query == nil || p.Refund == nil || p.Reconcile == nil || p.AmountScale != 100 {
		t.Fatalf("provider = %+v", p)
	}
	if !slices.Contains(p.Capabilities, "refund") || !slices.Contains(p.Capabilities, "reconcile") || !payments.CanRefundThrough("wechatpay") {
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
	t.Parallel()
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
	t.Parallel()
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

// deliverRefund posts a signed refund notification as WeChat would.
func deliverRefund(t *testing.T, client *laraveltest.Client, keys wechatpaytest.Keys, event string, refund map[string]any) *webtest.Response {
	t.Helper()
	body, header := keys.RefundNotification(wechatpaytest.APIV3Key, event, refund)
	browser := client.NewBrowser()
	for k := range header {
		browser = browser.WithHeader(k, header.Get(k))
	}
	return browser.PostBody("/payments/wechatpay/notify", "application/json", body)
}

// paidWithPendingRefund pays a 10 yuan payment and starts a refund of amount
// fen that WeChat still has to process.
func paidWithPendingRefund(t *testing.T, client *laraveltest.Client, keys wechatpaytest.Keys, amount int64) (payments.Payment, payments.Refund) {
	t.Helper()
	product := seedProduct(t, client, keys, mchID)
	fakeWeChat(client).Respond("api.mch.weixin.qq.com/v3/refund/domestic/refunds", httpclienttest.JSON(map[string]any{
		"refund_id": "50000", "status": "PROCESSING",
	}))
	payment := collect(t, client, product)
	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 1000, "currency": "CNY"},
	}).AssertOK()
	refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID, Amount: amount})
	if err != nil {
		t.Fatal(err)
	}
	if refund.Status != payments.RefundPending || refund.ProviderRef == nil {
		t.Fatalf("refund = %+v", refund)
	}
	return payment, refund
}

func refundNotice(payment payments.Payment, refund payments.Refund, state string, amount int) map[string]any {
	return map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "transaction_id": "420000",
		"out_refund_no": *refund.ProviderRef, "refund_id": "50000", "refund_status": state,
		"amount": map[string]any{"total": 1000, "refund": amount, "payer_total": 1000, "payer_refund": amount},
	}
}

func TestRefundNotificationSettlesAPendingRefund(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	payment, refund := paidWithPendingRefund(t, client, keys, 400)

	deliverRefund(t, client, keys, "REFUND.SUCCESS", refundNotice(payment, refund, "SUCCESS", 400)).AssertOK().AssertSee("SUCCESS")
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundSucceeded})
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})

	// WeChat retries until answered; a repeat changes nothing.
	deliverRefund(t, client, keys, "REFUND.SUCCESS", refundNotice(payment, refund, "SUCCESS", 400)).AssertOK()
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundSucceeded})
}

func TestAbnormalRefundNotificationFailsTheRefundAndReopensThePayment(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	payment, refund := paidWithPendingRefund(t, client, keys, 1000)
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "refunded"})

	deliverRefund(t, client, keys, "REFUND.ABNORMAL", refundNotice(payment, refund, "ABNORMAL", 1000)).AssertOK()

	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundFailed, "error": "wechatpay: refund abnormal"})
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
}

func TestRefundNotificationsThatDontMatchAreRefusedOrIgnored(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	payment, refund := paidWithPendingRefund(t, client, keys, 400)

	other := refundNotice(payment, refund, "SUCCESS", 400)
	other["mchid"] = "1900009999"
	deliverRefund(t, client, keys, "REFUND.SUCCESS", other).AssertStatus(http.StatusBadRequest)

	// Not a refund we made: acknowledged so WeChat stops, nothing changes.
	unknown := refundNotice(payment, refund, "SUCCESS", 400)
	unknown["out_refund_no"] = "R999-" + *payment.ProviderRef
	deliverRefund(t, client, keys, "REFUND.SUCCESS", unknown).AssertOK()

	// The refund WeChat reports is not the one we asked for.
	deliverRefund(t, client, keys, "REFUND.SUCCESS", refundNotice(payment, refund, "SUCCESS", 1)).AssertStatus(http.StatusInternalServerError)

	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": payments.RefundPending})
}

func TestStatementReadsTheDownloadedTradeBill(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	seedProduct(t, client, keys, mchID)
	file := wechatpaytest.Bill(
		map[string]string{
			"交易时间": "2026-12-07 10:00:00", "微信订单号": "420000", "商户订单号": "P7T1", "交易状态": "SUCCESS",
			"货币种类": "CNY", "订单金额": "10.00", "手续费": "0.06",
		},
		map[string]string{
			"交易时间": "2026-12-07 11:00:00", "微信订单号": "420000", "商户订单号": "P7T1", "交易状态": "REFUND",
			"货币种类": "CNY", "微信退款单号": "50000", "商户退款单号": "R3-P7T1", "退款金额": "4.00", "退款状态": "SUCCESS",
			"订单金额": "0.00", "手续费": "-0.02",
		},
	)
	fake := httpclienttest.New(client).
		Respond("api.mch.weixin.qq.com/v3/bill/tradebill*", httpclienttest.JSON(map[string]any{
			"download_url": "https://api.mch.weixin.qq.com/v3/billdownload/file?token=abc",
			"hash_type":    "SHA1", "hash_value": wechatpaytest.BillHash(file),
		})).
		Respond("api.mch.weixin.qq.com/v3/billdownload/file*", httpclienttest.Text(string(file)))
	params := map[string]string{
		"mch_id": mchID, "app_id": "wx123", "serial_no": wechatpaytest.SerialNo, "api_v3_key": wechatpaytest.APIV3Key,
		"private_key": keys.MerchantPrivatePEM,
	}
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))

	items, err := payments.Statement(client.Context(), "wechatpay", module.PaymentReconcile{From: day, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	want := []module.PaymentReconcileItem{
		{Kind: "collect", ProviderRef: "P7T1", MerchantSn: "P7T1", Status: "paid", Amount: 1000, Fee: 6, Currency: "cny"},
		{Kind: "refund", ProviderRef: "R3-P7T1", MerchantSn: "P7T1", Status: "refunded", Amount: 400, Fee: -2, Currency: "cny"},
	}
	if !slices.Equal(items, want) {
		t.Fatalf("items = %+v", items)
	}

	sent := fake.Sent()
	if len(sent) != 2 || !strings.HasSuffix(sent[0].URL, "/v3/bill/tradebill?bill_date=2026-12-07&bill_type=ALL") {
		t.Fatalf("sent = %+v", sent)
	}
	if err := keys.VerifyRequest(sent[1].Header.Get("Authorization"), "GET", "/v3/billdownload/file?token=abc", nil); err != nil {
		t.Fatal(err)
	}
}

func TestStatementRefusesATamperedBillAndForeignDownloadHost(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	file := wechatpaytest.Bill(map[string]string{"商户订单号": "P7T1", "交易状态": "SUCCESS", "订单金额": "10.00"})
	params := map[string]string{
		"mch_id": mchID, "app_id": "wx123", "serial_no": wechatpaytest.SerialNo, "api_v3_key": wechatpaytest.APIV3Key,
		"private_key": keys.MerchantPrivatePEM,
	}
	req := module.PaymentReconcile{From: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), Params: params}
	var downloadURL, hash string
	httpclienttest.New(client).
		Respond("api.mch.weixin.qq.com/v3/bill/tradebill*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			return httpclienttest.JSON(map[string]any{"download_url": downloadURL, "hash_type": "SHA1", "hash_value": hash})
		})).
		Respond("*/v3/billdownload/file*", httpclienttest.Text(string(file)))
	link := func(url, sum string) { downloadURL, hash = url, sum }
	link("https://api.mch.weixin.qq.com/v3/billdownload/file?token=abc", "0000")
	if _, err := payments.Statement(client.Context(), "wechatpay", req); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("err = %v", err)
	}

	link("https://evil.test/v3/billdownload/file?token=abc", wechatpaytest.BillHash(file))
	if _, err := payments.Statement(client.Context(), "wechatpay", req); err == nil || !strings.Contains(err.Error(), "not on the API host") {
		t.Fatalf("err = %v", err)
	}
}

func TestStatementOfADayWithoutOneIsEmpty(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	httpclienttest.New(client).Respond("api.mch.weixin.qq.com/v3/bill/tradebill*",
		httpclienttest.JSON(map[string]any{"code": "NO_STATEMENT_EXIST", "message": "no bill"}).WithStatus(404))
	params := map[string]string{
		"mch_id": mchID, "app_id": "wx123", "serial_no": wechatpaytest.SerialNo, "api_v3_key": wechatpaytest.APIV3Key,
		"private_key": keys.MerchantPrivatePEM,
	}

	items, err := payments.Statement(client.Context(), "wechatpay", module.PaymentReconcile{
		From: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), Params: params,
	})
	if err != nil || len(items) != 0 {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}

func TestARefundWithoutAnAnswerIsSentAgainUnderTheSameNumber(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	product := seedProduct(t, client, keys, mchID)
	fake := fakeWeChat(client).Respond("api.mch.weixin.qq.com/v3/refund/domestic/refunds", httpclienttest.NewSequence(
		httpclienttest.Status(http.StatusGatewayTimeout),
		httpclienttest.Status(http.StatusGatewayTimeout),
		httpclienttest.JSON(map[string]any{"refund_id": "50000", "status": "SUCCESS"}),
		httpclienttest.Status(http.StatusGatewayTimeout),
		httpclienttest.JSON(map[string]any{"code": "NOT_ENOUGH", "message": "balance low"}).WithStatus(http.StatusForbidden),
	))
	payment := collect(t, client, product)
	deliver(t, client, keys, wechatpaytest.APIV3Key, map[string]any{
		"mchid": mchID, "out_trade_no": *payment.ProviderRef, "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1000, "payer_total": 1000, "currency": "CNY"},
	}).AssertOK()
	refundOf := func(amount int64) payments.Refund {
		t.Helper()
		refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID, Amount: amount})
		if err != nil || refund.Status != payments.RefundPending || refund.Error == "" {
			t.Fatalf("refund = %+v, %v", refund, err)
		}
		return refund
	}
	reconcile := func(updated, failed int) {
		t.Helper()
		res, err := payments.ReconcileRefunds(client.Context(), 0, 10)
		if err != nil || res.Checked != 1 || res.Updated != updated || res.Failed != failed {
			t.Fatalf("reconcile = %+v, %v", res, err)
		}
	}

	first := refundOf(400)
	// It may have gone through, so its money can't be refunded again.
	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: payment.ID, Amount: 700}); err == nil {
		t.Fatal("more than what is left was refunded")
	}
	reconcile(0, 1)
	reconcile(1, 0)
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": first.ID, "status": "succeeded", "error": ""})
	numbers := map[any]bool{}
	for _, req := range fake.Sent() {
		if strings.HasSuffix(req.URL, "/refunds") {
			numbers[req.Data()["out_refund_no"]] = true
		}
	}
	if len(numbers) != 1 {
		t.Fatalf("one refund went out as %v", numbers)
	}

	second := refundOf(600)
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "refunded"})
	reconcile(1, 0)
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": second.ID, "status": "failed"})
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": "paid"})
}

func TestAnAcceptedRefundIsNotFailedByALaterRefusal(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	keys := wechatpaytest.NewKeys(t)
	_, refund := paidWithPendingRefund(t, client, keys, 400)
	if _, err := db.Table("payment_products").Where("id", ">", 0).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("payment_credentials").Where("id", ">", 0).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}

	if _, err := payments.ReconcileRefunds(client.Context(), 0, 10); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": "pending"})
}
