package payments

import "testing"

func TestKnownCurrency(t *testing.T) {
	t.Parallel()
	if !KnownCurrency("vnd") || !KnownCurrency("CNY") {
		t.Fatal("expected common currencies")
	}
	if KnownCurrency("") || KnownCurrency("ZZZ") {
		t.Fatal("expected unknown")
	}
	if len(Currencies()) < 10 {
		t.Fatalf("expected a common list, got %d", len(Currencies()))
	}
	if got := DefaultScale("VND"); got != 1 {
		t.Fatalf("VND scale = %d, want 1", got)
	}
	if got := DefaultScale("cny"); got != 100 {
		t.Fatalf("CNY scale = %d, want 100", got)
	}
	if got := DefaultScale("USDT-TRC20"); got != 1_000_000 {
		t.Fatalf("USDT scale = %d", got)
	}
	if !IsCryptoCurrency("usdt-trc20") || IsCryptoCurrency("CNY") {
		t.Fatal("expected crypto kind only on USDT codes")
	}
}
