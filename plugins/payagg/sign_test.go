package payagg

import "testing"

func TestSignJustPayMatchesDocExampleShape(t *testing.T) {
	params := map[string]string{
		"amount":     "100",
		"merchantSn": "M001",
		"timestamp":  "123",
		"sign":       "ignore",
		"empty":      "",
	}
	got := SignJustPay(params, "secret")
	// amount=100&merchantSn=M001&timestamp=123&secret=secret
	want := SignJustPay(map[string]string{
		"amount":     "100",
		"merchantSn": "M001",
		"timestamp":  "123",
	}, "secret")
	if got != want || len(got) != 32 {
		t.Fatalf("sign=%q", got)
	}
	if !VerifyJustPay(params, "secret", got) {
		t.Fatal("verify failed")
	}
	if VerifyJustPay(params, "secret", "deadbeef") {
		t.Fatal("expected mismatch")
	}
}
