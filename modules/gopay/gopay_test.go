package gopay_test

import (
	"testing"

	"app/internal/module"
	"app/tests"
)

func TestProvidersRegistered(t *testing.T) {
	t.Parallel()
	tests.Seeded(t, "admin@example.com")
	paypal := module.PaymentProviderNamed("paypal")
	if paypal == nil || paypal.Checkout == nil || paypal.Notify == nil || paypal.Refund == nil {
		t.Fatalf("paypal provider=%v", paypal)
	}
	if paypal.AmountScale != 100 {
		t.Fatalf("paypal scale=%d", paypal.AmountScale)
	}
	apple := module.PaymentProviderNamed("apple")
	if apple == nil || apple.Checkout == nil || apple.Notify == nil {
		t.Fatalf("apple provider=%v", apple)
	}
}
