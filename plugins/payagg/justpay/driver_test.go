package justpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"plugins/payagg"
)

func TestJustPayRegistersUnderOwnName(t *testing.T) {
	d := payagg.Named("justpay")
	if d == nil || d.Name() != "justpay" {
		t.Fatalf("Named(justpay) = %v", d)
	}
	if d.AmountScale() != 10000 {
		t.Errorf("AmountScale = %d", d.AmountScale())
	}
}

func TestJustPayDoesNotAdvertiseRefundOrReconcile(t *testing.T) {
	d := Driver{}

	if payagg.Supports(d, "refund") || payagg.Supports(d, "reconcile") {
		t.Fatalf("capabilities = %v", d.Capabilities())
	}
	for _, c := range []string{"collect", "payout", "query", "balance"} {
		if !payagg.Supports(d, c) {
			t.Errorf("missing capability %q in %v", c, d.Capabilities())
		}
	}
	if _, err := d.Refund(context.Background(), payagg.Config{}, payagg.RefundRequest{}); !errors.Is(err, payagg.ErrUnsupported) {
		t.Errorf("Refund err = %v", err)
	}
	if _, err := d.Reconcile(context.Background(), payagg.Config{}, payagg.ReconcileRequest{}); !errors.Is(err, payagg.ErrUnsupported) {
		t.Errorf("Reconcile err = %v", err)
	}
}

func TestJustPayCredentialPrefix(t *testing.T) {
	d := Driver{}
	params := d.MapCredential(map[string]string{
		"merchant_sn": "M1", "api_secret": "sec", "gateway": "https://gw.test", "extra": "x",
	})
	if params["justpay_merchant_sn"] != "M1" || params["justpay_api_secret"] != "sec" || params["justpay_gateway"] != "https://gw.test" {
		t.Fatalf("MapCredential = %#v", params)
	}
	if params["extra"] != "x" {
		t.Errorf("lost extra: %#v", params)
	}

	cfg := d.ApplyParams(payagg.Config{}, map[string]string{
		"justpay_merchant_sn": "M1", "justpay_api_secret": "sec", "justpay_gateway": "https://gw.test/",
		"ocean_merchant_sn": "ignored",
	})
	if cfg != (payagg.Config{MerchantSn: "M1", APISecret: "sec", Gateway: "https://gw.test"}) {
		t.Fatalf("ApplyParams = %#v", cfg)
	}
}

func TestFromEnvReadsJustPayKeys(t *testing.T) {
	t.Setenv("JUSTPAY_MERCHANT_SN", " M9 ")
	t.Setenv("JUSTPAY_API_SECRET", "s3")
	t.Setenv("JUSTPAY_GATEWAY", "https://gw.test/")
	t.Setenv("OCEAN_MERCHANT_SN", "other")

	if got := FromEnv(); got != (Config{MerchantSn: "M9", APISecret: "s3", Gateway: "https://gw.test"}) {
		t.Fatalf("FromEnv = %#v", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCollectSignsAndParsesQR(t *testing.T) {
	var gotForm map[string]string
	SetHTTPClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/merchant/payin/create" || r.Method != http.MethodPost {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		_ = r.ParseForm()
		gotForm = map[string]string{}
		for k := range r.PostForm {
			gotForm[k] = r.PostForm.Get(k)
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"errorCode":"SUCCEED","data":{"tradeSn":"T1","payDataType":"QR","payData":"qr-data"}}`)),
		}, nil
	})})
	t.Cleanup(func() { SetHTTPClient(nil) })

	cfg := payagg.Config{MerchantSn: "M1", APISecret: "sec", Gateway: "https://gw.test"}
	res, err := Driver{}.Collect(context.Background(), cfg, payagg.CollectRequest{
		ID: 7, Amount: 100000, Currency: "vnd", Params: map[string]string{"callback_url": "https://app.test/n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "qrcode" || res.QRCode != "qr-data" || res.ProviderRef != "T1" {
		t.Fatalf("result = %#v", res)
	}
	if gotForm["merchantTradeSn"] != "P7" || gotForm["currency"] != "VND" || gotForm["merchantSn"] != "M1" {
		t.Errorf("form = %#v", gotForm)
	}
	if !payagg.VerifyJustPay(gotForm, "sec", gotForm["sign"]) {
		t.Error("request signature does not verify")
	}
}

func TestCollectRequiresCredentials(t *testing.T) {
	_, err := Driver{}.Collect(context.Background(), payagg.Config{}, payagg.CollectRequest{ID: 1})
	if err == nil || !strings.HasPrefix(err.Error(), "justpay:") {
		t.Fatalf("err = %v", err)
	}
}
