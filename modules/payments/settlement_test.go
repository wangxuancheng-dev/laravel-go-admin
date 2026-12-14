package payments_test

import (
	"errors"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/model"

	"app/internal/module"
	"app/modules/payments"
	"app/tests"
)

func TestApplyUpdatePublishesPaidOnce(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	dispatched := eventtest.New(client, eventtest.Only(payments.Paid{}))
	payment := payments.Payment{
		Provider: "test", Status: payments.StatusPending, Source: "billing",
		Amount: 500, AmountScale: 100, Currency: "usd", IdempotencyKey: "settlement-once",
	}
	if err := model.Create(client.Context(), &payment); err != nil {
		t.Fatal(err)
	}
	update := module.PaymentUpdate{
		PaymentID: payment.ID, Provider: payment.Provider, ProviderRef: "provider-1",
		Status: payments.StatusPaid, PaidAmount: payment.Amount,
	}

	if _, err := payments.ApplyUpdate(client.Context(), update); err != nil {
		t.Fatal(err)
	}
	if _, err := payments.ApplyUpdate(client.Context(), update); err != nil {
		t.Fatal(err)
	}

	dispatched.AssertDispatchedTimes[payments.Paid](1)
	client.AssertDatabaseHas("payments", db.Values{
		"id": payment.ID, "status": payments.StatusPaid, "provider_ref": update.ProviderRef,
	})
}

func TestPaidNoticesMustCarryTheAmount(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	payment := payments.Payment{
		Provider: "test", Status: payments.StatusPending, Source: "billing",
		Amount: 500, AmountScale: 100, Currency: "usd", IdempotencyKey: "settlement-amount",
	}
	if err := model.Create(client.Context(), &payment); err != nil {
		t.Fatal(err)
	}
	for _, paid := range []int64{0, 499} {
		if _, err := payments.ApplyUpdate(client.Context(), module.PaymentUpdate{
			PaymentID: payment.ID, Provider: payment.Provider, Status: payments.StatusPaid, PaidAmount: paid,
		}); err == nil {
			t.Fatalf("a paid notice for %d settled a 500 payment", paid)
		}
	}
	client.AssertDatabaseHas("payments", db.Values{"id": payment.ID, "status": payments.StatusPending})
}

func TestConcurrentRefundReservationsCannotExceedPayment(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	payment := payments.Payment{
		Provider: "test", Status: payments.StatusPaid, Source: "billing",
		Amount: 100, AmountScale: 1, Currency: "usd", IdempotencyKey: "refund-race",
	}
	if err := model.Create(client.Context(), &payment); err != nil {
		t.Fatal(err)
	}

	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := payments.RefundPayment(db.Concurrent(client.Context()), payments.RefundInput{
				PaymentID: payment.ID,
				Amount:    60,
				Manual:    true,
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	var succeeded, rejected int
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, payments.ErrRefundAmount):
			rejected++
		default:
			t.Fatalf("unexpected refund error: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("refunds: %d succeeded, %d rejected", succeeded, rejected)
	}
	if amount, err := payments.RefundedAmount(client.Context(), payment.ID); err != nil || amount != 60 {
		t.Fatalf("refunded amount = %d, err %v", amount, err)
	}
}
