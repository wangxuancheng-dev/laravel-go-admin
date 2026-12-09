package apple

import (
	"context"
	"testing"

	sdk "github.com/go-pay/gopay/apple"
)

func TestMapCredential(t *testing.T) {
	out := MapCredential(map[string]string{
		"api_secret": "sekrit",
		"app_id":     "com.example.app",
		"sandbox":    "1",
		"gateway":    "https://verify.test",
	})
	cfg := ApplyParams(DefaultConfig(), out)
	if !cfg.Enabled() || cfg.SharedSecret != "sekrit" || cfg.BundleID != "com.example.app" {
		t.Fatalf("cfg=%+v", cfg)
	}
	if !cfg.Sandbox || cfg.VerifyURL != "https://verify.test" {
		t.Fatalf("sandbox/url=%+v", cfg)
	}
}

func TestSettlePaid(t *testing.T) {
	orig := verifyReceipt
	t.Cleanup(func() { verifyReceipt = orig })
	verifyReceipt = func(ctx context.Context, url, pwd, receipt string) (*sdk.VerifyResponse, error) {
		if pwd != "sekrit" || receipt != "r1" {
			t.Fatalf("pwd=%q receipt=%q url=%q", pwd, receipt, url)
		}
		return &sdk.VerifyResponse{
			Status: 0,
			Receipt: &sdk.Receipt{
				BundleId: "com.example.app",
				InApp: []*sdk.InApp{{
					ProductId:     "coins_100",
					TransactionId: "tx-1",
				}},
			},
		}, nil
	}

	cfg := Config{SharedSecret: "sekrit", BundleID: "com.example.app", VerifyURL: "https://verify.test"}
	got, err := Settle(context.Background(), cfg, SettleRequest{PaymentID: 9, Receipt: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paid" || got.ProviderRef != "tx-1" || got.ProductID != "coins_100" {
		t.Fatalf("got=%+v", got)
	}
}

func TestSettleFailedStatus(t *testing.T) {
	orig := verifyReceipt
	t.Cleanup(func() { verifyReceipt = orig })
	verifyReceipt = func(ctx context.Context, url, pwd, receipt string) (*sdk.VerifyResponse, error) {
		return &sdk.VerifyResponse{Status: 21002}, nil
	}
	got, err := Settle(context.Background(), Config{SharedSecret: "sekrit"}, SettleRequest{PaymentID: 1, Receipt: "bad"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" {
		t.Fatalf("got=%+v", got)
	}
}

func TestSettleSandboxRetry(t *testing.T) {
	orig := verifyReceipt
	t.Cleanup(func() { verifyReceipt = orig })
	calls := 0
	verifyReceipt = func(ctx context.Context, url, pwd, receipt string) (*sdk.VerifyResponse, error) {
		calls++
		if calls == 1 {
			if url != sdk.UrlProd {
				t.Fatalf("first url=%q", url)
			}
			return &sdk.VerifyResponse{Status: 21007}, nil
		}
		if url != sdk.UrlSandbox {
			t.Fatalf("retry url=%q", url)
		}
		return &sdk.VerifyResponse{
			Status: 0,
			Receipt: &sdk.Receipt{InApp: []*sdk.InApp{{
				ProductId: "p", TransactionId: "t",
			}}},
		}, nil
	}
	got, err := Settle(context.Background(), Config{SharedSecret: "sekrit"}, SettleRequest{PaymentID: 3, Receipt: "r"})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || got.Status != "paid" {
		t.Fatalf("calls=%d got=%+v", calls, got)
	}
}
