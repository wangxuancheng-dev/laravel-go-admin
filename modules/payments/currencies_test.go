package payments

import "testing"

func TestKnownCurrency(t *testing.T) {
	if !KnownCurrency("vnd") || !KnownCurrency("CNY") {
		t.Fatal("expected common currencies")
	}
	if KnownCurrency("") || KnownCurrency("ZZZ") {
		t.Fatal("expected unknown")
	}
	if len(Currencies()) < 10 {
		t.Fatalf("expected a common list, got %d", len(Currencies()))
	}
}
