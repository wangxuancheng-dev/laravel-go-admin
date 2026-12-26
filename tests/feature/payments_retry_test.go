package feature_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/modules/payments"
	"app/modules/wallet"
)

// Hooks for records of source "flaky" fail the first time they run.
func init() {
	var failed sync.Map
	once := func(key string, p payments.Payment) error {
		if p.Source != "flaky" {
			return nil
		}
		if _, again := failed.LoadOrStore(key+p.IdempotencyKey, true); again {
			return nil
		}
		return errors.New("flaky hook")
	}
	payments.OnPaid(func(_ context.Context, p payments.Payment) error { return once("paid", p) })
	payments.OnRefunded(func(_ context.Context, p payments.Payment, _ payments.Refund) error { return once("refunded", p) })
}

func TestWorkASettledPaymentStillOwesIsRetried(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	ctx := client.Context()
	// Cut short after it was marked paid, before any hook ran.
	p := payments.Payment{
		Provider: "alipay", Status: payments.StatusPaid, Source: "flaky", Amount: 1000, AmountScale: 100,
		Currency: "cny", IdempotencyKey: t.Name(), HooksDue: true,
	}
	// Settled before hooks_due existed: not touched.
	old := payments.Payment{
		Provider: "alipay", Status: payments.StatusPaid, Source: "collect", Amount: 700, AmountScale: 100,
		Currency: "cny", IdempotencyKey: t.Name() + "-old",
	}
	for _, row := range []*payments.Payment{&p, &old} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	retry := func(olderThan time.Duration, checked, updated int) {
		t.Helper()
		res, err := payments.RetryHooks(ctx, olderThan, 10)
		if err != nil || res.Checked != checked || res.Updated != updated {
			t.Fatalf("retry = %+v, %v, want %d checked and %d updated", res, err, checked, updated)
		}
	}
	balance := func(want int64) {
		t.Helper()
		client.AssertDatabaseHas("wallet_accounts", db.Values{"currency": "CNY", "balance": want})
	}

	retry(time.Hour, 0, 0) // may still be on its way
	retry(0, 1, 0)
	balance(1000) // one failing hook doesn't hold up the others
	client.AssertDatabaseHas("payments", db.Values{"id": p.ID, "hooks_due": true})
	retry(0, 1, 1)
	retry(0, 0, 0)
	balance(1000)

	refund, err := payments.RefundPayment(ctx, payments.RefundInput{PaymentID: p.ID, Amount: 400, Manual: true})
	if err == nil {
		t.Fatal("the refund's failing hook went unreported")
	}
	client.AssertDatabaseHas("payment_refunds", db.Values{"id": refund.ID, "hooks_due": true})
	retry(0, 1, 1)
	balance(600)
	retry(0, 0, 0)
}

func TestARefundFirstCreditsWhatThePaymentStillOwes(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	p := payments.Payment{
		Provider: "alipay", Status: payments.StatusPaid, Source: "collect", Amount: 1000, AmountScale: 100,
		Currency: "cny", IdempotencyKey: t.Name(), HooksDue: true,
	}
	if err := model.Create(client.Context(), &p); err != nil {
		t.Fatal(err)
	}
	if _, err := payments.RefundPayment(client.Context(), payments.RefundInput{PaymentID: p.ID, Manual: true}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("wallet_entries", 2)
	client.AssertDatabaseHas("wallet_accounts", db.Values{"currency": "CNY", "balance": 0})
}

func TestADepositApprovalCutShortIsCreditedLater(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	platform := tenancy.Platform(client.Context())
	now := date.Now(platform)
	if err := db.Table("wallet_deposit_requests").Insert(platform, db.Values{
		"tenant_id": acme.ID, "tenant_code": acme.Code, "currency": "CNY", "scale": 100, "amount": 50,
		"status": wallet.DepositApproved, "credit_due": true, "created_at": now, "updated_at": now.Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := wallet.CreditApprovedDeposits(platform); err != nil {
			t.Fatal(err)
		}
	}
	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	account, err := model.Query[wallet.Account]().Where("currency", "=", "CNY").First(tenantCtx)
	if err != nil || account.Balance != 5000 {
		t.Fatalf("balance = %d, %v, want 5000 once", account.Balance, err)
	}
	client.AssertDatabaseHas("wallet_deposit_requests", db.Values{"tenant_id": acme.ID, "credit_due": false})
}
