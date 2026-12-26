package wechatpay_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"plugins/wechatpay"
	"plugins/wechatpay/wechatpaytest"
)

func config(t *testing.T) (wechatpay.Config, wechatpaytest.Keys) {
	t.Helper()
	keys := wechatpaytest.NewKeys(t)
	return wechatpay.Config{
		AppID: "wx123", MchID: "1900000109", SerialNo: wechatpaytest.SerialNo,
		PrivateKey: keys.MerchantPrivatePEM, APIV3Key: wechatpaytest.APIV3Key,
		PlatformPublicKey: keys.PlatformPublicPEM, PlatformPublicKeyID: wechatpaytest.PlatformKeyID,
		TradeType: wechatpay.MethodNative, APIBase: "https://api.mch.weixin.qq.com",
	}, keys
}

func app(t *testing.T) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{wechatpay.New()}})
	return client, httpclienttest.New(client)
}

func TestNativeOrderIsSignedAndReturnsTheQRCode(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("api.mch.weixin.qq.com/v3/pay/transactions/native", httpclienttest.JSON(map[string]any{"code_url": "weixin://wxpay/bizpayurl?pr=abc"}))

	charge, err := wechatpay.CreateOrder(client.Context(), cfg, wechatpay.Order{
		OutTradeNo: "P7T1", Description: "Top up", NotifyURL: "https://shop.test/payments/wechatpay/notify",
		Amount: 1234, Currency: "cny",
	})
	if err != nil {
		t.Fatal(err)
	}
	if charge.CodeURL != "weixin://wxpay/bizpayurl?pr=abc" || charge.Method != wechatpay.MethodNative {
		t.Fatalf("charge = %+v", charge)
	}

	sent := fake.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d requests", len(sent))
	}
	auth := sent[0].Header.Get("Authorization")
	if !strings.HasPrefix(auth, "WECHATPAY2-SHA256-RSA2048 ") || !strings.Contains(auth, `mchid="1900000109"`) {
		t.Fatalf("authorization = %q", auth)
	}
	if err := keys.VerifyRequest(auth, "POST", "/v3/pay/transactions/native", sent[0].Body); err != nil {
		t.Fatal(err)
	}
	body := sent[0].Data()
	amount, _ := body["amount"].(map[string]any)
	if body["out_trade_no"] != "P7T1" || body["appid"] != "wx123" || amount["total"] != float64(1234) || amount["currency"] != "CNY" {
		t.Fatalf("body = %v", body)
	}
}

func TestJSAPIOrderNeedsAnOpenIDAndReturnsSignedParams(t *testing.T) {
	cfg, _ := config(t)
	client, fake := app(t)
	fake.Respond("api.mch.weixin.qq.com/v3/pay/transactions/jsapi", httpclienttest.JSON(map[string]any{"prepay_id": "wx201410272009395522657a690389285100"}))

	order := wechatpay.Order{OutTradeNo: "P8T1", Description: "Top up", NotifyURL: "https://shop.test/n", Amount: 100, Method: "jsapi"}
	if _, err := wechatpay.CreateOrder(client.Context(), cfg, order); err == nil {
		t.Fatal("want an error without an openid")
	}
	order.OpenID = "o-user"
	charge, err := wechatpay.CreateOrder(client.Context(), cfg, order)
	if err != nil {
		t.Fatal(err)
	}
	p := charge.JSAPI
	if p["package"] != "prepay_id=wx201410272009395522657a690389285100" || p["signType"] != "RSA" || p["paySign"] == "" || p["appId"] != "wx123" {
		t.Fatalf("params = %v", p)
	}
}

func TestH5OrderRedirectsBackToTheReturnURL(t *testing.T) {
	cfg, _ := config(t)
	client, fake := app(t)
	fake.Respond("api.mch.weixin.qq.com/v3/pay/transactions/h5", httpclienttest.JSON(map[string]any{"h5_url": "https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=x"}))

	charge, err := wechatpay.CreateOrder(client.Context(), cfg, wechatpay.Order{
		OutTradeNo: "P9T1", NotifyURL: "https://shop.test/n", Amount: 100, Method: "h5", ReturnURL: "https://shop.test/pay",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(charge.H5URL, "&redirect_url=https%3A%2F%2Fshop.test%2Fpay") {
		t.Fatalf("h5 url = %s", charge.H5URL)
	}
}

func TestAPIErrorsCarryTheWeChatCode(t *testing.T) {
	cfg, _ := config(t)
	client, fake := app(t)
	fake.Respond("api.mch.weixin.qq.com/*", httpclienttest.JSON(map[string]any{"code": "PARAM_ERROR", "message": "bad amount"}).WithStatus(400))

	_, err := wechatpay.CreateOrder(client.Context(), cfg, wechatpay.Order{OutTradeNo: "P1T1", NotifyURL: "https://shop.test/n", Amount: 1})
	if err == nil || !strings.Contains(err.Error(), "PARAM_ERROR: bad amount") {
		t.Fatalf("err = %v", err)
	}
}

func TestQueryOrderReadsTheTradeState(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("api.mch.weixin.qq.com/v3/pay/transactions/out-trade-no/*", httpclienttest.JSON(map[string]any{
		"mchid": "1900000109", "out_trade_no": "P7T1", "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1234, "payer_total": 1234, "currency": "CNY"},
	}))

	tx, err := wechatpay.QueryOrder(client.Context(), cfg, "P7T1")
	if err != nil {
		t.Fatal(err)
	}
	if tx.Status() != "paid" || tx.Amount.Total != 1234 || tx.TransactionID != "420000" {
		t.Fatalf("tx = %+v", tx)
	}
	sent := fake.Sent()[0]
	if sent.Method != http.MethodGet {
		t.Fatalf("method = %s", sent.Method)
	}
	if err := keys.VerifyRequest(sent.Header.Get("Authorization"), "GET", "/v3/pay/transactions/out-trade-no/P7T1?mchid=1900000109", nil); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyNotifyDecryptsASignedNotification(t *testing.T) {
	cfg, keys := config(t)
	body, header := keys.Notification(cfg.APIV3Key, map[string]any{
		"mchid": cfg.MchID, "out_trade_no": "P7T1", "transaction_id": "420000", "trade_state": "SUCCESS",
		"amount": map[string]any{"total": 1234, "payer_total": 1234, "currency": "CNY"},
	})

	tx, err := wechatpay.VerifyNotify(cfg, header, body)
	if err != nil {
		t.Fatal(err)
	}
	if tx.OutTradeNo != "P7T1" || tx.Status() != "paid" || tx.Amount.Total != 1234 || tx.MchID != cfg.MchID {
		t.Fatalf("tx = %+v", tx)
	}
}

func TestVerifyNotifyRefusesForgedOrMisaddressedNotifications(t *testing.T) {
	cfg, keys := config(t)
	body, header := keys.Notification(cfg.APIV3Key, map[string]any{"out_trade_no": "P7T1", "trade_state": "SUCCESS"})

	tampered := append([]byte(nil), body...)
	tampered[len(tampered)-3] ^= 1
	if _, err := wechatpay.VerifyNotify(cfg, header, tampered); err == nil {
		t.Error("tampered body verified")
	}

	other := header.Clone()
	other.Set("Wechatpay-Serial", "SOMEONE_ELSE")
	if _, err := wechatpay.VerifyNotify(cfg, other, body); err == nil {
		t.Error("unknown serial verified")
	}

	stale := header.Clone()
	stale.Set("Wechatpay-Timestamp", "1")
	if _, err := wechatpay.VerifyNotify(cfg, stale, body); err == nil {
		t.Error("stale timestamp verified")
	}

	wrongKey := cfg
	wrongKey.APIV3Key = "ffffffffffffffffffffffffffffffff"
	if _, err := wechatpay.VerifyNotify(wrongKey, header, body); err == nil {
		t.Error("decrypted with the wrong APIv3 key")
	}

	unsigned := cfg
	unsigned.PlatformPublicKey = ""
	if _, err := wechatpay.VerifyNotify(unsigned, header, body); err == nil {
		t.Error("verified without a platform key")
	}
}

func TestOutTradeNoRoundTripsThePaymentID(t *testing.T) {
	sn := wechatpay.OutTradeNo(42, time.Unix(1700000000, 0))
	if !strings.HasPrefix(sn, "P42T1700000000") || len(sn) != 24 ||
		sn == wechatpay.OutTradeNo(42, time.Unix(1700000000, 0)) || wechatpay.PaymentID(sn) != 42 {
		t.Fatalf("sn = %s id = %d", sn, wechatpay.PaymentID(sn))
	}
	if wechatpay.PaymentID("X42") != 0 || wechatpay.PaymentID("Pabc") != 0 {
		t.Fatal("foreign order numbers must map to 0")
	}
}

func TestWithParamsOverlaysACredential(t *testing.T) {
	cfg := wechatpay.Config{AppID: "env-app", MchID: "env-mch", APIBase: "https://api.mch.weixin.qq.com"}.WithParams(map[string]string{
		"mch_id": "cred-mch", "api_base": "https://mock.test/", "private_key": `-----BEGIN X-----\nabc\n-----END X-----`,
	})
	if cfg.AppID != "env-app" || cfg.MchID != "cred-mch" || cfg.APIBase != "https://mock.test" || !strings.Contains(cfg.PrivateKey, "\nabc\n") {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestRefundIsSignedAndPostedWithTheOrderTotal(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("api.mch.weixin.qq.com/v3/refund/domestic/refunds", httpclienttest.JSON(map[string]any{
		"refund_id": "50000", "out_refund_no": "R3-P7T1", "status": "PROCESSING",
	}))

	res, err := wechatpay.Refund(client.Context(), cfg, wechatpay.RefundRequest{
		OutTradeNo: "P7T1", OutRefundNo: wechatpay.RefundNo(3, "P7T1"), Amount: 300, Total: 1234, Reason: "late",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status() != "pending" || res.RefundID != "50000" || res.OutRefundNo != "R3-P7T1" {
		t.Fatalf("res = %+v", res)
	}

	sent := fake.Sent()
	if len(sent) != 1 || sent[0].Method != http.MethodPost {
		t.Fatalf("sent = %+v", sent)
	}
	if err := keys.VerifyRequest(sent[0].Header.Get("Authorization"), "POST", "/v3/refund/domestic/refunds", sent[0].Body); err != nil {
		t.Fatal(err)
	}
	body := sent[0].Data()
	amount, _ := body["amount"].(map[string]any)
	if body["out_trade_no"] != "P7T1" || body["out_refund_no"] != "R3-P7T1" || body["reason"] != "late" ||
		amount["refund"] != float64(300) || amount["total"] != float64(1234) || amount["currency"] != "CNY" {
		t.Fatalf("body = %v", body)
	}
}

func TestRefundSucceedsOrFailsByWeChatState(t *testing.T) {
	cfg, _ := config(t)
	in := wechatpay.RefundRequest{OutTradeNo: "P7T1", OutRefundNo: "R3-P7T1", Amount: 100, Total: 100}
	refund := func(answer httpclienttest.Answer) (wechatpay.RefundResult, error) {
		client, fake := app(t)
		fake.Respond("api.mch.weixin.qq.com/*", answer)
		return wechatpay.Refund(client.Context(), cfg, in)
	}

	res, err := refund(httpclienttest.JSON(map[string]any{"refund_id": "1", "out_refund_no": "R3-P7T1", "status": "SUCCESS"}))
	if err != nil || res.Status() != "refunded" {
		t.Fatalf("res = %+v err = %v", res, err)
	}

	if _, err := refund(httpclienttest.JSON(map[string]any{"refund_id": "1", "out_refund_no": "R3-P7T1", "status": "ABNORMAL"})); err == nil || !strings.Contains(err.Error(), "abnormal") {
		t.Fatalf("err = %v", err)
	}

	if _, err := refund(httpclienttest.JSON(map[string]any{"code": "NOT_ENOUGH", "message": "balance low"}).WithStatus(403)); err == nil || !strings.Contains(err.Error(), "NOT_ENOUGH: balance low") {
		t.Fatalf("err = %v", err)
	}
}

func TestRefundRefusesBadAmountsWithoutCallingWeChat(t *testing.T) {
	cfg, _ := config(t)
	client, fake := app(t)
	for _, in := range []wechatpay.RefundRequest{
		{OutTradeNo: "P1T1", OutRefundNo: "R1", Amount: 0, Total: 100},
		{OutTradeNo: "P1T1", OutRefundNo: "R1", Amount: 101, Total: 100},
		{OutTradeNo: "", OutRefundNo: "R1", Amount: 1, Total: 100},
	} {
		if _, err := wechatpay.Refund(client.Context(), cfg, in); err == nil {
			t.Errorf("refund %+v accepted", in)
		}
	}
	fake.AssertNothingSent()
}

func TestVerifyEventDecryptsARefundNotification(t *testing.T) {
	cfg, keys := config(t)
	body, header := keys.RefundNotification(wechatpaytest.APIV3Key, "REFUND.SUCCESS", map[string]any{
		"mchid": "1900000109", "out_trade_no": "P7T1", "out_refund_no": "R3-P7T1", "refund_status": "SUCCESS",
		"amount": map[string]any{"total": 1000, "refund": 400},
	})

	event, err := wechatpay.VerifyEvent(cfg, header, body)
	if err != nil || !event.IsRefund() {
		t.Fatalf("event = %+v, err = %v", event, err)
	}
	refund, err := event.Refund()
	if err != nil || refund.OutRefundNo != "R3-P7T1" || refund.Amount.Refund != 400 || refund.Status() != "refunded" {
		t.Fatalf("refund = %+v, err = %v", refund, err)
	}
	for state, want := range map[string]string{"CLOSED": "failed", "ABNORMAL": "failed", "PROCESSING": "pending"} {
		if got := (wechatpay.RefundNotice{State: state}).Status(); got != want {
			t.Errorf("%s -> %s, want %s", state, got, want)
		}
	}

	// A payment notification is still readable through the old entry point.
	body, header = keys.Notification(wechatpaytest.APIV3Key, map[string]any{"out_trade_no": "P7T1", "trade_state": "SUCCESS"})
	if tx, err := wechatpay.VerifyNotify(cfg, header, body); err != nil || tx.Status() != "paid" {
		t.Fatalf("tx = %+v, err = %v", tx, err)
	}
}

func TestParseBillReadsRowsAndStopsAtTheSummary(t *testing.T) {
	rows, err := wechatpay.ParseBill(wechatpaytest.Bill(
		map[string]string{"商户订单号": "P1T1", "交易状态": "SUCCESS", "货币种类": "cny", "订单金额": "0.01", "手续费": "0.00"},
		map[string]string{"商户订单号": "P2T1", "交易状态": "SUCCESS", "订单金额": "1234.5", "手续费": "7.41"},
	))
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	if rows[0].Currency != "CNY" || rows[0].Total != 1 || rows[1].Total != 123450 || rows[1].Fee != 741 || rows[1].IsRefund() {
		t.Fatalf("rows = %+v", rows)
	}
	if _, err := wechatpay.ParseBill([]byte("not,a,bill\n")); err == nil {
		t.Fatal("want an error for an unrecognised header")
	}
}
