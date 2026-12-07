package justpay

import "testing"

func TestMapBankCode(t *testing.T) {
	code, ok := MapBankCode("VN_VCB")
	if !ok || code != "VCB" {
		t.Fatalf("got %q %v", code, ok)
	}
	if _, ok := MapBankCode("NOPE"); ok {
		t.Fatal("expected miss")
	}
}
