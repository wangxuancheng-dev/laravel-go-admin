package stripe_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"plugins/stripe"
)

func TestVerifyAndParseAcceptsAnyMatchingV1Signature(t *testing.T) {
	secret := "whsec_test"
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{}}}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(payload)))
	good := hex.EncodeToString(mac.Sum(nil))

	header := "t=" + ts + ",v1=deadbeef,v1=" + good
	ev, err := stripe.VerifyAndParse(secret, payload, header)
	if err != nil {
		t.Fatalf("expected match on second v1: %v", err)
	}
	if ev.ID != "evt_1" {
		t.Fatalf("event=%+v", ev)
	}

	if _, err := stripe.VerifyAndParse(secret, payload, "t="+ts+",v1=deadbeef,v1=cafebabe"); err == nil {
		t.Fatal("expected mismatch when no v1 matches")
	}
}

func TestDashboardURLs(t *testing.T) {
	live := stripe.Config{SecretKey: "sk_live_x"}
	if got := live.CustomerURL("cus_1"); got != "https://dashboard.stripe.com/customers/cus_1" {
		t.Fatalf("live customer=%q", got)
	}
	if got := live.PricesURL(); got != "https://dashboard.stripe.com/prices" {
		t.Fatalf("live prices=%q", got)
	}

	test := stripe.Config{SecretKey: "sk_test"}
	if got := test.CustomerURL("cus_1"); got != "https://dashboard.stripe.com/test/customers/cus_1" {
		t.Fatalf("test customer=%q", got)
	}
	if got := test.PricesURL(); got != "https://dashboard.stripe.com/test/prices" {
		t.Fatalf("test prices=%q", got)
	}
	if got := (stripe.Config{}).PricesURL(); got != "" {
		t.Fatalf("off prices=%q", got)
	}
}

func TestListPricesAndGetPrice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/prices":
			if r.URL.Query().Get("active") != "true" || r.URL.Query().Get("type") != "recurring" {
				t.Fatalf("query=%v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"price_1","currency":"usd","unit_amount":2900,
				"nickname":"Monthly","product":{"name":"Pro"},"recurring":{"interval":"month"}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/prices/price_1":
			_, _ = w.Write([]byte(`{"id":"price_1","currency":"usd","unit_amount":2900,
				"nickname":"Monthly","product":{"name":"Pro"},"recurring":{"interval":"month"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{stripe.New()}})
	cfg := stripe.Config{SecretKey: "sk_test", APIBase: srv.URL}
	list, err := stripe.ListPrices(client.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "price_1" || list[0].Currency != "usd" ||
		list[0].UnitAmount != 2900 || list[0].ProductName != "Pro" || list[0].Interval != "month" {
		t.Fatalf("list=%+v", list)
	}

	got, err := stripe.GetPrice(client.Context(), cfg, "price_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "price_1" || got.Nickname != "Monthly" {
		t.Fatalf("price=%+v", got)
	}
}
