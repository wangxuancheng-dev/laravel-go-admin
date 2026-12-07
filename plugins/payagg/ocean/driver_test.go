package ocean

import (
	"context"
	"errors"
	"testing"

	"plugins/payagg"
)

func TestOceanDoesNotAdvertiseRefundOrReconcile(t *testing.T) {
	d := Driver{}

	if payagg.Supports(d, "refund") || payagg.Supports(d, "reconcile") {
		t.Fatalf("capabilities = %v", d.Capabilities())
	}
	if !payagg.Supports(d, "collect") || !payagg.Supports(d, "query") {
		t.Fatalf("capabilities = %v", d.Capabilities())
	}
	if _, err := d.Refund(context.Background(), payagg.Config{}, payagg.RefundRequest{}); !errors.Is(err, payagg.ErrUnsupported) {
		t.Errorf("Refund err = %v", err)
	}
	if _, err := d.Reconcile(context.Background(), payagg.Config{}, payagg.ReconcileRequest{}); !errors.Is(err, payagg.ErrUnsupported) {
		t.Errorf("Reconcile err = %v", err)
	}
}
