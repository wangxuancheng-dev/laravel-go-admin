package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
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
					// Accepts a refund as pending and settles it through its callback:
					// the form's refund_ref, status and amount.
					Name: "asyncrefundfake",
					Refund: func(_ context.Context, req module.PaymentRefund) (module.PaymentRefundResult, error) {
						return module.PaymentRefundResult{ProviderRef: fmt.Sprintf("AR-%d", req.RefundID), Status: "pending"}, nil
					},
					Notify: func(r *web.Request) (module.PaymentNotifyResult, error) {
						if err := r.ParseForm(); err != nil {
							return module.PaymentNotifyResult{}, err
						}
						amount, _ := strconv.ParseInt(r.PostForm.Get("amount"), 10, 64)
						return module.PaymentNotifyResult{
							Refunds: []module.PaymentRefundUpdate{{
								Provider: "asyncrefundfake", ProviderRef: r.PostForm.Get("refund_ref"),
								Status: r.PostForm.Get("status"), Amount: amount, Error: "card closed",
							}},
							Response: web.Text("OK"),
						}, nil
					},
				},
				{
					Name: "refusedrefundfake",
					Refund: func(context.Context, module.PaymentRefund) (module.PaymentRefundResult, error) {
						return module.PaymentRefundResult{ProviderRef: "RR-1", Status: "failed"}, nil
					},
				},
				{
					Name: "queryfake",
					Query: func(context.Context, module.PaymentQuery) (module.PaymentQueryResult, error) {
						return module.PaymentQueryResult{Status: "paid", PaidAmount: 500}, nil
					},
				},
				{
					Name: "statementfake",
					Reconcile: func(_ context.Context, req module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
						if req.From.Format(time.DateOnly) == "2026-12-05" {
							return []module.PaymentReconcileItem{
								{Kind: "refund", ProviderRef: "SF-refund", Status: "refunded", Amount: 100, Currency: "cny"},
							}, nil
						}
						return []module.PaymentReconcileItem{
							{Kind: "collect", ProviderRef: "SF-1", MerchantSn: "SF-1", Status: "paid", Amount: 1000, Currency: "cny"},
							{Kind: "collect", ProviderRef: "SF-2", MerchantSn: "SF-2", Status: "paid", Amount: 500, Currency: "cny"},
							{Kind: "collect", ProviderRef: "SF-missing", MerchantSn: "SF-missing", Status: "paid", Amount: 200, Currency: "cny"},
						}, nil
					},
				},
			},
		})
	})
}

func paidPayment(t *testing.T, ctx context.Context, provider string, amount int64) payments.Payment {
	t.Helper()
	p := payments.Payment{
		Provider: provider, Status: payments.StatusPaid, Source: "collect", SourceID: "u1",
		Amount: amount, AmountScale: payments.DefaultAmountScale(provider), Currency: "vnd",
		IdempotencyKey: fmt.Sprintf("test-%s-%d", t.Name(), amount),
	}
	if err := model.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestManualRefundsCanBePartialThenFinishThePayment(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), fakePayProvider, 1000)
	refundURL := fmt.Sprintf("/admin/payments/%d/refund", p.ID)

	client.ActingAs(&admin).Get("/admin/payments").AssertOK().AssertInertia("admin/payments/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("payments", 1)
			props.Equals("payments.0.can_refund", true)
			props.Equals("payments.0.refund_on_api", false)
		})

	// 4 whole units of a 10-unit payment (fakepay scales by 100).
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{
		"amount": 4, "reason": "late", "manual": true,
	}).AssertRedirect("/admin/payments")
	client.AssertDatabaseHas("payment_refunds", db.Values{
		"payment_id": p.ID, "amount": int64(400), "mode": "manual", "status": "succeeded", "reason": "late",
	})
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "paid"})

	// More than what is left is refused.
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"amount": 7, "manual": true}).AssertUnprocessable()

	// Blank refunds the rest and closes the payment.
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"manual": true}).AssertRedirect("/admin/payments")
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "refunded"})
	got, err := payments.RefundedAmount(client.Context(), p.ID)
	if err != nil || got != 1000 {
		t.Fatalf("refunded %d, err %v", got, err)
	}

	// A refunded payment takes no more.
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"manual": true}).AssertRedirect("/admin/payments")
	n, err := model.Query[payments.Refund]().Where("payment_id", "=", p.ID).Count(client.Context())
	if err != nil || n != 2 {
		t.Fatalf("a refunded payment took another refund: %d rows, err %v", n, err)
	}
}

func TestChannelWithoutRefundAPIRefusesNonManualRefund(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), fakePayProvider, 500)

	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID}); err == nil {
		t.Fatal("fakepay has no refund API, want an error")
	}
	n, _ := model.Query[payments.Refund]().Count(client.Context())
	if n != 0 {
		t.Fatalf("a refused refund left %d rows", n)
	}
}

func TestRefundGoesThroughTheChannelWhenItHasAnAPI(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	registerFakeChannels()
	client, admin := seeded(t, "admin@example.com")
	pending := payments.Payment{
		Provider: "queryfake", Status: payments.StatusPending, Source: "collect",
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
	client.ActingAs(&admin).Post("/admin/payments/reconcile", nil).AssertRedirect("/admin/payments")
	client.AssertDatabaseHas("payments", db.Values{"id": pending.ID, "status": "pending"})

	res, err = payments.ReconcilePending(client.Context(), 0, 10)
	if err != nil || res.Checked != 1 || res.Updated != 1 {
		t.Fatalf("reconcile = %#v err %v", res, err)
	}
	client.AssertDatabaseHas("payments", db.Values{"id": pending.ID, "status": "paid"})
}

func TestRefundNotifySettlesAPendingRefund(t *testing.T) {
	t.Parallel()
	registerFakeChannels()
	client, _ := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), "asyncrefundfake", 1000)

	refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID, Amount: 400})
	if err != nil {
		t.Fatal(err)
	}
	if refund.Status != payments.RefundPending || refund.ProviderRef == nil {
		t.Fatalf("refund = %#v", refund)
	}
	notify := func(ref, status string, amount int) {
		client.NewBrowser().Post("/payments/asyncrefundfake/notify", url.Values{
			"refund_ref": {ref}, "status": {status}, "amount": {strconv.Itoa(amount)},
		}).AssertOK()
	}

	// A notice for a refund we never made is acknowledged and changes nothing.
	notify("AR-999", "refunded", 400)
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": "pending"})

	// A notice that disagrees about the amount is refused.
	client.NewBrowser().Post("/payments/asyncrefundfake/notify", url.Values{
		"refund_ref": {*refund.ProviderRef}, "status": {"refunded"}, "amount": {"999"},
	}).AssertStatus(http.StatusInternalServerError)
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": "pending"})

	notify(*refund.ProviderRef, "refunded", 400)
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": "succeeded"})
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "paid"})

	// A repeat is idempotent, while a conflicting terminal state is refused.
	notify(*refund.ProviderRef, "refunded", 400)
	client.NewBrowser().Post("/payments/asyncrefundfake/notify", url.Values{
		"refund_ref": {*refund.ProviderRef}, "status": {"failed"}, "amount": {"400"},
	}).AssertStatus(http.StatusInternalServerError)
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": "succeeded"})
}

func TestStatementMatchPairsChannelRowsWithLocalPayments(t *testing.T) {
	t.Parallel()
	registerFakeChannels()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	ref1, ref2 := "SF-1", "SF-2"
	ok := payments.Payment{
		Provider: "statementfake", Status: payments.StatusPaid, Source: "collect",
		Amount: 1000, Currency: "cny", ProviderRef: &ref1, IdempotencyKey: "stmt-ok",
	}
	mismatch := payments.Payment{
		Provider: "statementfake", Status: payments.StatusPaid, Source: "collect",
		Amount: 999, Currency: "cny", ProviderRef: &ref2, IdempotencyKey: "stmt-amt",
	}
	if err := model.Create(ctx, &ok); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &mismatch); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/admin/payments/statements").AssertOK().AssertInertia("admin/payments/Statement")
	client.ActingAs(&admin).Get("/admin/payments/statements?provider=statementfake&day=2026-12-01").
		AssertOK().AssertInertia("admin/payments/Statement").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("result.counts.matched", float64(1))
			props.Equals("result.counts.amount_mismatch", float64(1))
			props.Equals("result.counts.unmatched_statement", float64(1))
		})
}

func TestStatementListsEveryLocalPaymentOfItsDayMissingFromIt(t *testing.T) {
	t.Parallel()
	registerFakeChannels()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	add := func(key string, paidAt time.Time) payments.Payment {
		t.Helper()
		p := payments.Payment{
			Provider: "statementfake", Status: payments.StatusPaid, Source: "collect",
			Amount: 1000, Currency: "cny", ProviderRef: &key, IdempotencyKey: key, PaidAt: &paidAt,
		}
		if err := model.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// December 5 in Beijing, where the channels cut the day.
	start := time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC)
	add("before", start.Add(-time.Second))
	add("after", start.Add(24*time.Hour))
	add("last", start.Add(24*time.Hour-time.Second))
	for i := range 500 {
		add("in-"+strconv.Itoa(i), start)
	}
	// Its refund being on the statement doesn't put the payment there.
	refunded := add("refunded", start)
	ref := "SF-refund"
	if err := model.Create(ctx, &payments.Refund{
		PaymentID: refunded.ID, Amount: 100, Currency: "cny", Mode: payments.RefundModeProvider,
		Status: payments.RefundSucceeded, ProviderRef: &ref,
	}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/admin/payments/statements?provider=statementfake&day=2026-12-05").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("result.counts.matched", float64(1))
			props.Equals("result.counts.unmatched_local", float64(502))
		})
}

func TestRefundNotifyClosesAndReopensThePayment(t *testing.T) {
	t.Parallel()
	registerFakeChannels()
	client, _ := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), "asyncrefundfake", 1000)

	refund, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	// The pending refund already claims the whole payment.
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "refunded"})

	// The channel rejects it: the money is still ours, so the payment reopens
	// and can be refunded again.
	client.NewBrowser().Post("/payments/asyncrefundfake/notify", url.Values{
		"refund_ref": {*refund.ProviderRef}, "status": {"failed"},
	}).AssertOK()
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "status": "failed", "error": "card closed"})
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "paid"})
	got, err := payments.RefundedAmount(client.Context(), p.ID)
	if err != nil || got != 0 {
		t.Fatalf("refunded %d, err %v", got, err)
	}

	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileReachesNewPaymentsPastAbandonedOnes(t *testing.T) {
	t.Parallel()
	registerFakeChannels()
	client, _ := seeded(t, "admin@example.com")
	ctx := client.Context()
	add := func(key, provider string, amount int64) payments.Payment {
		t.Helper()
		p := payments.Payment{
			Provider: provider, Status: payments.StatusPending, Source: "collect",
			Amount: amount, Currency: "usd", IdempotencyKey: key,
		}
		if err := model.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	add("no-query", "refundfake", 500) // its channel can't be asked
	add("abandoned-1", "queryfake", 1) // the channel's answer (500) never fits
	add("abandoned-2", "queryfake", 1)
	paid := add("paid", "queryfake", 500)

	for range 2 {
		client.Travel(time.Minute)
		if _, err := payments.ReconcilePending(ctx, 0, 2); err != nil {
			t.Fatal(err)
		}
	}
	client.AssertDatabaseHas("payments", db.Values{"id": paid.ID, "status": "paid"})
}

func TestARefundTheChannelAnswersAsFailedIsNotRecordedAsDone(t *testing.T) {
	t.Parallel()
	registerFakeChannels()
	client, _ := seeded(t, "admin@example.com")
	p := paidPayment(t, client.Context(), "refusedrefundfake", 900)

	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID}); err == nil {
		t.Fatal("want an error")
	}
	client.AssertDatabaseHas("payment_refunds", db.Values{"payment_id": p.ID, "status": "failed"})
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "status": "paid"})
}
