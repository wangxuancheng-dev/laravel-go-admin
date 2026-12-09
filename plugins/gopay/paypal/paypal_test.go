package paypal

import (
	"testing"
	"time"
)

func TestFormatAndParseAmount(t *testing.T) {
	if got := FormatAmount(1099, 100); got != "10.99" {
		t.Fatalf("FormatAmount= %q", got)
	}
	if got := ParseAmount("10.99", 100); got != 1099 {
		t.Fatalf("ParseAmount= %d", got)
	}
	if got := ParseAmount("8", 100); got != 800 {
		t.Fatalf("ParseAmount whole= %d", got)
	}
	if got := FormatAmount(8, 1); got != "8" {
		t.Fatalf("FormatAmount scale1= %q", got)
	}
}

func TestMapOrderStatus(t *testing.T) {
	if MapOrderStatus("COMPLETED") != "paid" {
		t.Fatal("completed")
	}
	if MapOrderStatus("VOIDED") != "failed" {
		t.Fatal("voided")
	}
	if MapOrderStatus("APPROVED") != "pending" {
		t.Fatal("approved")
	}
}

func TestPaymentIDRoundTrip(t *testing.T) {
	sn := merchantCustomID(42, time.Unix(1700000000, 0))
	if sn != "P42T1700000000" {
		t.Fatalf("sn=%q", sn)
	}
	if PaymentID(sn) != 42 {
		t.Fatalf("id=%d", PaymentID(sn))
	}
	if PaymentID("bad") != 0 {
		t.Fatal("bad id")
	}
}

func TestMapCredential(t *testing.T) {
	out := MapCredential(map[string]string{
		"client_id":  "cid",
		"api_secret": "sekrit",
		"webhook_id": "wh",
		"sandbox":    "true",
		"gateway":    "https://api.test/",
	})
	cfg := ApplyParams(DefaultConfig(), out)
	if !cfg.Enabled() || cfg.ClientID != "cid" || cfg.Secret != "sekrit" || cfg.WebhookID != "wh" {
		t.Fatalf("cfg=%+v", cfg)
	}
	if !cfg.Sandbox || cfg.APIBase != "https://api.test" {
		t.Fatalf("sandbox/base=%+v", cfg)
	}
}
