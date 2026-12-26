package alipay_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"plugins/alipay"
	"plugins/alipay/alipaytest"
)

func config(t *testing.T) (alipay.Config, alipaytest.Keys) {
	t.Helper()
	keys := alipaytest.NewKeys(t)
	return alipay.Config{
		AppID: "2021000000000001", PrivateKey: keys.AppPrivatePEM, AlipayPublicKey: keys.AlipayPublicPEM,
		Gateway: "https://openapi.alipay.com/gateway.do", PayMethod: alipay.MethodPage,
	}, keys
}

func app(t *testing.T) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{alipay.New()}})
	return client, httpclienttest.New(client)
}

func TestPageTradeIsASignedRedirectURL(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)

	charge, err := alipay.CreateTrade(client.Context(), cfg, alipay.Trade{
		OutTradeNo: "P7T1", Subject: "Top up", Amount: 1234,
		NotifyURL: "https://shop.test/payments/alipay/notify", ReturnURL: "https://shop.test/pay",
	})
	if err != nil {
		t.Fatal(err)
	}
	fake.AssertNothingSent()

	u, err := url.Parse(charge.URL)
	if err != nil || u.Host != "openapi.alipay.com" {
		t.Fatalf("url = %q (%v)", charge.URL, err)
	}
	q := u.Query()
	if q.Get("method") != "alipay.trade.page.pay" || q.Get("notify_url") != "https://shop.test/payments/alipay/notify" || q.Get("return_url") != "https://shop.test/pay" {
		t.Fatalf("query = %v", q)
	}
	if !strings.Contains(q.Get("biz_content"), `"total_amount":"12.34"`) || !strings.Contains(q.Get("biz_content"), "FAST_INSTANT_TRADE_PAY") {
		t.Fatalf("biz_content = %s", q.Get("biz_content"))
	}
	if err := keys.VerifyRequest(q); err != nil {
		t.Fatal(err)
	}
}

func TestQRTradeCallsPrecreateAndVerifiesTheResponse(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("openapi.alipay.com/*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
		return httpclienttest.Text(string(keys.Response("alipay.trade.precreate", map[string]any{
			"code": "10000", "msg": "Success", "out_trade_no": "P7T1", "qr_code": "https://qr.alipay.com/bax0001",
		})))
	}))

	charge, err := alipay.CreateTrade(client.Context(), cfg, alipay.Trade{
		OutTradeNo: "P7T1", Subject: "Top up", Amount: 100, NotifyURL: "https://shop.test/n", Method: "qr",
	})
	if err != nil {
		t.Fatal(err)
	}
	if charge.QRCode != "https://qr.alipay.com/bax0001" {
		t.Fatalf("charge = %+v", charge)
	}
	sent := fake.Sent()[0]
	form, _ := url.ParseQuery(string(sent.Body))
	if form.Get("method") != "alipay.trade.precreate" {
		t.Fatalf("form = %v", form)
	}
	if err := keys.VerifyRequest(form); err != nil {
		t.Fatal(err)
	}
}

func TestResponseWithABadSignatureIsRefused(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	good := string(keys.Response("alipay.trade.precreate", map[string]any{"code": "10000", "qr_code": "https://qr.alipay.com/real"}))
	fake.Respond("openapi.alipay.com/*", httpclienttest.Text(strings.Replace(good, "real", "evil", 1)))

	_, err := alipay.CreateTrade(client.Context(), cfg, alipay.Trade{OutTradeNo: "P1T1", Amount: 1, NotifyURL: "https://shop.test/n", Method: "qr"})
	if err == nil || !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("err = %v", err)
	}
}

func TestAPIErrorsCarryTheSubCode(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("openapi.alipay.com/*", httpclienttest.Text(string(keys.Response("alipay.trade.query", map[string]any{
		"code": "40004", "msg": "Business Failed", "sub_code": "ACQ.TRADE_NOT_EXIST", "sub_msg": "trade not exist",
	}))))

	_, err := alipay.QueryTrade(client.Context(), cfg, "P1T1")
	if err == nil || !strings.Contains(err.Error(), "ACQ.TRADE_NOT_EXIST: trade not exist") {
		t.Fatalf("err = %v", err)
	}
}

func TestQueryTradeReadsTheTradeStatus(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("openapi.alipay.com/*", httpclienttest.Text(string(keys.Response("alipay.trade.query", map[string]any{
		"code": "10000", "msg": "Success", "out_trade_no": "P7T1", "trade_no": "2024", "trade_status": "TRADE_SUCCESS", "total_amount": "12.34",
	}))))

	tx, err := alipay.QueryTrade(client.Context(), cfg, "P7T1")
	if err != nil {
		t.Fatal(err)
	}
	fen, _ := tx.AmountFen()
	if tx.Status() != "paid" || fen != 1234 || tx.TradeNo != "2024" {
		t.Fatalf("tx = %+v", tx)
	}
}

func TestVerifyNotifyAcceptsASignedNotification(t *testing.T) {
	cfg, keys := config(t)
	form := keys.Notification(map[string]string{
		"app_id": cfg.AppID, "out_trade_no": "P7T1", "trade_no": "2024", "trade_status": "TRADE_SUCCESS",
		"total_amount": "12.34", "notify_id": "n1",
	})
	flat := map[string]string{}
	for k := range form {
		flat[k] = form.Get(k)
	}

	tx, err := alipay.VerifyNotify(cfg, flat)
	if err != nil {
		t.Fatal(err)
	}
	if tx.OutTradeNo != "P7T1" || tx.Status() != "paid" || tx.TotalAmount != "12.34" {
		t.Fatalf("tx = %+v", tx)
	}
}

func TestVerifyNotifyRefusesForgedNotifications(t *testing.T) {
	cfg, keys := config(t)
	form := keys.Notification(map[string]string{"app_id": cfg.AppID, "out_trade_no": "P7T1", "trade_status": "TRADE_SUCCESS", "total_amount": "12.34", "seller_id": "S1"})
	flat := map[string]string{}
	for k := range form {
		flat[k] = form.Get(k)
	}

	forged := map[string]string{}
	for k, v := range flat {
		forged[k] = v
	}
	forged["total_amount"] = "0.01"
	if _, err := alipay.VerifyNotify(cfg, forged); err == nil {
		t.Error("tampered amount verified")
	}

	other := cfg
	other.AppID = "other-app"
	if _, err := alipay.VerifyNotify(other, flat); err == nil {
		t.Error("notification for another app verified")
	}

	seller := cfg
	seller.SellerID = "S2"
	if _, err := alipay.VerifyNotify(seller, flat); err == nil {
		t.Error("notification for another seller verified")
	}

	noKey := cfg
	noKey.AlipayPublicKey = ""
	if _, err := alipay.VerifyNotify(noKey, flat); err == nil {
		t.Error("verified without a public key")
	}

	delete(flat, "sign")
	if _, err := alipay.VerifyNotify(cfg, flat); err == nil {
		t.Error("unsigned notification verified")
	}
}

func TestAmountsConvertExactly(t *testing.T) {
	for fen, yuan := range map[int64]string{0: "0.00", 5: "0.05", 100: "1.00", 1234: "12.34", 99999999: "999999.99"} {
		if got := alipay.FenToYuan(fen); got != yuan {
			t.Errorf("FenToYuan(%d) = %s, want %s", fen, got, yuan)
		}
		if back, err := alipay.YuanToFen(yuan); err != nil || back != fen {
			t.Errorf("YuanToFen(%s) = %d, %v", yuan, back, err)
		}
	}
	if got, _ := alipay.YuanToFen("12.3"); got != 1230 {
		t.Errorf("12.3 -> %d", got)
	}
	for _, bad := range []string{"", "abc", "1.234", ".5"} {
		if _, err := alipay.YuanToFen(bad); err == nil {
			t.Errorf("YuanToFen(%q) accepted", bad)
		}
	}
}

func TestOutTradeNoRoundTripsThePaymentID(t *testing.T) {
	sn := alipay.OutTradeNo(42, time.Unix(1700000000, 0))
	if !strings.HasPrefix(sn, "P42T1700000000") || len(sn) != 24 ||
		sn == alipay.OutTradeNo(42, time.Unix(1700000000, 0)) || alipay.PaymentID(sn) != 42 || alipay.PaymentID("X1") != 0 {
		t.Fatalf("sn = %s", sn)
	}
}

func TestBareBase64KeysAreAccepted(t *testing.T) {
	_, keys := config(t)
	bare := strings.Join(strings.Split(strings.TrimSpace(keys.AppPrivatePEM), "\n")[1:], "")
	bare = strings.TrimSuffix(bare, "-----END PRIVATE KEY-----")
	if _, err := alipay.ParsePrivateKey(bare); err != nil {
		t.Fatal(err)
	}
}

func TestRefundCallsTheTradeRefundAPIAndReadsFundChange(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("openapi.alipay.com/*", httpclienttest.Text(string(keys.Response("alipay.trade.refund", map[string]any{
		"code": "10000", "msg": "Success", "trade_no": "2024", "out_trade_no": "P7T1", "fund_change": "Y", "refund_fee": "3.00",
	}))))

	res, err := alipay.Refund(client.Context(), cfg, alipay.RefundRequest{
		OutTradeNo: "P7T1", OutRequestNo: alipay.RefundNo(3, "P7T1"), Amount: 300, Reason: "late",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status() != "refunded" || res.TradeNo != "2024" {
		t.Fatalf("res = %+v", res)
	}

	form, _ := url.ParseQuery(string(fake.Sent()[0].Body))
	if form.Get("method") != "alipay.trade.refund" {
		t.Fatalf("form = %v", form)
	}
	if err := keys.VerifyRequest(form); err != nil {
		t.Fatal(err)
	}
	biz := form.Get("biz_content")
	for _, want := range []string{`"out_trade_no":"P7T1"`, `"out_request_no":"R3-P7T1"`, `"refund_amount":"3.00"`, `"refund_reason":"late"`} {
		if !strings.Contains(biz, want) {
			t.Fatalf("biz_content = %s, missing %s", biz, want)
		}
	}
}

func TestRefundWithoutFundChangeIsPendingAndErrorsCarryTheSubCode(t *testing.T) {
	cfg, keys := config(t)
	in := alipay.RefundRequest{OutTradeNo: "P7T1", OutRequestNo: "R3-P7T1", Amount: 100}
	refund := func(node map[string]any) (alipay.RefundResult, error) {
		client, fake := app(t)
		fake.Respond("openapi.alipay.com/*", httpclienttest.Text(string(keys.Response("alipay.trade.refund", node))))
		return alipay.Refund(client.Context(), cfg, in)
	}

	res, err := refund(map[string]any{"code": "10000", "msg": "Success", "fund_change": "N"})
	if err != nil || res.Status() != "pending" {
		t.Fatalf("res = %+v err = %v", res, err)
	}

	_, err = refund(map[string]any{
		"code": "40004", "msg": "Business Failed", "sub_code": "ACQ.REFUND_AMT_NOT_EQUAL_TOTAL", "sub_msg": "too much",
	})
	if err == nil || !strings.Contains(err.Error(), "ACQ.REFUND_AMT_NOT_EQUAL_TOTAL: too much") {
		t.Fatalf("err = %v", err)
	}
}

func TestRefundRefusesBadInputWithoutCallingAlipay(t *testing.T) {
	cfg, _ := config(t)
	client, fake := app(t)
	for _, in := range []alipay.RefundRequest{
		{OutTradeNo: "P1T1", OutRequestNo: "R1", Amount: 0},
		{OutTradeNo: "", OutRequestNo: "R1", Amount: 1},
		{OutTradeNo: "P1T1", OutRequestNo: "", Amount: 1},
	} {
		if _, err := alipay.Refund(client.Context(), cfg, in); err == nil {
			t.Errorf("refund %+v accepted", in)
		}
	}
	fake.AssertNothingSent()
}

func TestParseBillArchiveFindsTheGBKDetailFile(t *testing.T) {
	rows, err := alipay.ParseBillArchive(alipaytest.BillArchive(
		map[string]string{"支付宝交易号": "2024", "商户订单号": "P7T1", "业务类型": "交易", "订单金额": "12.34", "服务费": "0.07"},
		map[string]string{"支付宝交易号": "2024", "商户订单号": "P7T1", "业务类型": "退款", "订单金额": "-1.00", "退款批次号/请求号": "R3-P7T1"},
	))
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	if !rows[0].IsTrade() || rows[0].Amount != 1234 || rows[0].Fee != 7 || rows[0].OutTradeNo != "P7T1" {
		t.Fatalf("trade = %+v", rows[0])
	}
	if !rows[1].IsRefund() || rows[1].Amount != -100 || rows[1].RefundNo != "R3-P7T1" {
		t.Fatalf("refund = %+v", rows[1])
	}
	if _, err := alipay.ParseBillArchive([]byte("not a zip")); err == nil {
		t.Fatal("want an error for a bad archive")
	}
}

func TestVerifyNotifyFlagsARefundNotification(t *testing.T) {
	cfg, keys := config(t)
	form := keys.Notification(map[string]string{
		"app_id": cfg.AppID, "out_trade_no": "P7T1", "trade_status": "TRADE_CLOSED", "total_amount": "10.00",
		"refund_fee": "10.00", "gmt_refund": "2026-12-08 09:00:00", "out_biz_no": "R3-P7T1",
	})
	flat := map[string]string{}
	for k := range form {
		flat[k] = form.Get(k)
	}

	tx, err := alipay.VerifyNotify(cfg, flat)
	if err != nil || !tx.IsRefund() || tx.OutBizNo != "R3-P7T1" {
		t.Fatalf("tx = %+v, err = %v", tx, err)
	}
}

func TestARepeatedRefundIsLookedUp(t *testing.T) {
	cfg, keys := config(t)
	client, fake := app(t)
	fake.Respond("openapi.alipay.com/*", httpclienttest.NewSequence(
		httpclienttest.Text(string(keys.Response("alipay.trade.refund", map[string]any{"code": "10000", "fund_change": "N"}))),
		httpclienttest.Text(string(keys.Response("alipay.trade.fastpay.refund.query", map[string]any{"code": "10000", "refund_status": "REFUND_SUCCESS"}))),
	))
	res, err := alipay.Refund(client.Context(), cfg, alipay.RefundRequest{OutTradeNo: "P7T1", OutRequestNo: "R3-P7T1", Amount: 100})
	if err != nil || res.Status() != "refunded" {
		t.Fatalf("res = %+v, %v", res, err)
	}
}

func TestAnAnswerThatSettlesNothingIsNotARefusal(t *testing.T) {
	cfg, keys := config(t)
	in := alipay.RefundRequest{OutTradeNo: "P7T1", OutRequestNo: "R3-P7T1", Amount: 100}
	for name, c := range map[string]struct {
		answer  httpclienttest.Answer
		unknown bool
	}{
		"gateway":      {httpclienttest.Status(502), true},
		"system error": {httpclienttest.Text(string(keys.Response("alipay.trade.refund", map[string]any{"code": "40004", "sub_code": "ACQ.SYSTEM_ERROR"}))), true},
		"refused":      {httpclienttest.Text(string(keys.Response("alipay.trade.refund", map[string]any{"code": "40004", "sub_code": "ACQ.SELLER_BALANCE_NOT_ENOUGH"}))), false},
	} {
		client, fake := app(t)
		fake.Respond("openapi.alipay.com/*", c.answer)
		_, err := alipay.Refund(client.Context(), cfg, in)
		if err == nil || errors.Is(err, alipay.ErrNoAnswer) != c.unknown {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
