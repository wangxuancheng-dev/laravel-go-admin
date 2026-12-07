package feature_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/module"
	"app/modules/payments"
)

var (
	fakeRefunds []module.PaymentRefund
	fakeOnce    sync.Once
)

// registerFakeChannels adds channels next to the real ones: one with a refund
// API and one that answers status queries. The registry is process-wide, so
// they are added once.
func registerFakeChannels() {
	fakeOnce.Do(func() {
		module.Register(module.Module{
			Name: "fake-channels",
			PaymentProviders: []module.PaymentProvider{
				{
					Name: "refundfake",
					Refund: func(_ context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
						fakeRefunds = append(fakeRefunds, req)
						return module.PaymentRefundResult{ProviderRef: fmt.Sprintf("RF-%d", req.RefundID), Status: "refunded"}, nil
					},
				},
				{
					Name: "queryfake",
					Query: func(context.Context, module.PaymentQuery) (module.PaymentQueryResult, error) {
						return module.PaymentQueryResult{Status: "paid", PaidAmount: 500}, nil
					},
				},
			},
		})
	})
}

func paidPayment(t *testing.T, ctx context.Context, provider string, amount int64) payments.Payment {
	t.Helper()
	p := payments.Payment{
		Provider: provider, Status: payments.StatusPaid, Source: "storefront", SourceID: "u1",
		Amount: amount, Currency: "vnd", IdempotencyKey: fmt.Sprintf("test-%s-%d", t.Name(), amount),
	}
	if err := model.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestManualRefundsCanBePartialThenFinishThePayment(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), "ocean", 100000)
	refundURL := fmt.Sprintf("/payments/%d/refund", p.ID)

	client.ActingAs(&admin).Get("/payments").AssertOK().AssertInertia("admin/payments/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("payments", 1)
			props.Equals("payments.0.can_refund", true)
			props.Equals("payments.0.refund_on_api", false)
		})

	// 4 whole units of a 10-unit payment (ocean scales by 10000).
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{
		"amount": 4, "reason": "late", "manual": true,
	}).AssertRedirect("/payments")
	client.AssertDatabaseHas("payment_refunds", db.Values{
		"payment_id": p.ID, "amount": int64(40000), "mode": "manual", "status": "succeeded", "reason": "late",
	})
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "paid"})

	// More than what is left is refused.
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"amount": 7, "manual": true}).AssertUnprocessable()

	// Blank refunds the rest and closes the payment.
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"manual": true}).AssertRedirect("/payments")
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "refunded"})
	got, err := payments.RefundedAmount(client.Context(), p.ID)
	if err != nil || got != 100000 {
		t.Fatalf("refunded %d, err %v", got, err)
	}

	// A refunded payment takes no more.
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"manual": true}).AssertRedirect("/payments")
	n, err := model.Query[payments.Refund]().Where("payment_id", "=", p.ID).Count(client.Context())
	if err != nil || n != 2 {
		t.Fatalf("a refunded payment took another refund: %d rows, err %v", n, err)
	}
}

func TestChannelWithoutRefundAPIRefusesNonManualRefund(t *testing.T) {
	client, _ := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), "ocean", 50000)

	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID}); err == nil {
		t.Fatal("ocean has no refund API, want an error")
	}
	n, _ := model.Query[payments.Refund]().Count(client.Context())
	if n != 0 {
		t.Fatalf("a refused refund left %d rows", n)
	}
}

func TestRefundGoesThroughTheChannelWhenItHasAnAPI(t *testing.T) {
	registerFakeChannels()
	client, _ := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), "refundfake", 900)
	fakeRefunds = nil

	refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID, Amount: 900})
	if err != nil {
		t.Fatal(err)
	}
	if refund.Mode != payments.RefundModeProvider || refund.ProviderRef == nil || *refund.ProviderRef != fmt.Sprintf("RF-%d", refund.ID) {
		t.Fatalf("refund = %#v", refund)
	}
	if len(fakeRefunds) != 1 || fakeRefunds[0].Amount != 900 || fakeRefunds[0].PaymentID != p.ID {
		t.Fatalf("channel saw %#v", fakeRefunds)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "refunded"})
}

func TestReconcilePendingAppliesTheChannelsAnswer(t *testing.T) {
	registerFakeChannels()
	client, admin := seeded(t, "admin@example.com")
	pending := payments.Payment{
		Provider: "queryfake", Status: payments.StatusPending, Source: "storefront",
		Amount: 500, Currency: "usd", IdempotencyKey: "reconcile-1",
	}
	if err := model.Create(client.Context(), &pending); err != nil {
		t.Fatal(err)
	}

	// Too new to be a lost callback: left alone.
	res, err := payments.ReconcilePending(client.Context(), 24*time.Hour, 10)
	if err != nil || res.Checked != 0 {
		t.Fatalf("fresh payment checked: %#v err %v", res, err)
	}
	client.ActingAs(&admin).Post("/payments/reconcile", nil).AssertRedirect("/payments")
	client.AssertDatabaseHas("payments", db.Values{"id": pending.ID, "status": "pending"})

	res, err = payments.ReconcilePending(client.Context(), 0, 10)
	if err != nil || res.Checked != 1 || res.Updated != 1 {
		t.Fatalf("reconcile = %#v err %v", res, err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": pending.ID, "status": "paid"})
}
