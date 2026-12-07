package wallet_test

import (
	"context"
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/events"
	"app/modules/payments"
	"app/modules/wallet"
	"app/tests"
)

func balance(t *testing.T, client *laraveltest.Client, currency string) int64 {
	t.Helper()
	account, err := model.Query[wallet.Account]().Where("currency", "=", currency).First(client.Context())
	if err != nil {
		t.Fatalf("no %s account: %v", currency, err)
	}

	return account.Balance
}

func payment(t *testing.T, ctx context.Context, p payments.Payment) payments.Payment {
	t.Helper()
	p.Status = payments.StatusPaid
	p.IdempotencyKey = fmt.Sprintf("%s-%s", t.Name(), p.Source)
	if err := model.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestAPaidCollectCreditsTheWalletOnceAndTheFeeDebitsIt(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{
		Provider: "ocean", Source: "order", SourceID: "1", Amount: 1000000, Currency: "vnd",
		Metadata: `{"fee":"20000"}`,
	})

	events.Publish(ctx, payments.Paid{Payment: p})
	events.Publish(ctx, payments.Paid{Payment: p})

	if got := balance(t, client, "VND"); got != 980000 {
		t.Fatalf("balance = %d, want the payment less its fee, once", got)
	}
	client.AssertDatabaseHas("wallet_entries", db.Values{"key": fmt.Sprintf("payment:%d:paid", p.ID), "kind": "credit", "amount": int64(1000000)})
	client.AssertDatabaseHas("wallet_entries", db.Values{"key": fmt.Sprintf("payment:%d:fee", p.ID), "kind": "debit", "amount": int64(20000), "balance_after": int64(980000)})
}

func TestBillingPaymentsAreNotTheWorkspacesMoney(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{Provider: "ocean", Source: "billing", SourceID: "pro", Amount: 50000, Currency: "vnd"})

	events.Publish(ctx, payments.Paid{Payment: p})

	client.AssertDatabaseCount("wallet_entries", 0)
}

func TestAFinishedPayoutAndARefundDebitTheWallet(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{Provider: "ocean", Source: "order", SourceID: "2", Amount: 1000000, Currency: "vnd"})
	events.Publish(ctx, payments.Paid{Payment: p})
	payout := payments.Payout{ID: 7, Provider: "ocean", Source: "withdrawal", SourceID: "9", Amount: 300000, Currency: "vnd"}

	events.Publish(ctx, payments.PayoutSucceedEvent{Payout: payout})
	events.Publish(ctx, payments.PayoutSucceedEvent{Payout: payout})
	events.Publish(ctx, payments.Refunded{Payment: p, Refund: payments.Refund{ID: 3, Amount: 100000, Status: payments.RefundSucceeded}})
	events.Publish(ctx, payments.Refunded{Payment: p, Refund: payments.Refund{ID: 4, Amount: 50000, Status: payments.RefundFailed}})

	if got := balance(t, client, "VND"); got != 600000 {
		t.Fatalf("balance = %d, want 1,000,000 - 300,000 payout - 100,000 refund", got)
	}
}

func TestAccountsKeepChannelUnitsApart(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()

	if _, err := wallet.Credit(ctx, wallet.Posting{Currency: "cny", Scale: 100, Amount: 500, Key: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(ctx, wallet.Posting{Currency: "CNY", Scale: 1, Amount: 7, Key: "b"}); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("wallet_accounts", 2)
	client.AssertDatabaseHas("wallet_accounts", db.Values{"currency": "CNY", "scale": int64(100), "balance": int64(500)})
}

func TestPlatformAdjustCreditsAndDebitsWithActorNote(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()

	if _, err := wallet.Adjust(ctx, wallet.AdjustInput{
		Kind: wallet.KindCredit, Currency: "CNY", Scale: 100, Amount: 10,
		Reason: "Offline bank transfer", Actor: "ops@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	if got := balance(t, client, "CNY"); got != 1000 {
		t.Fatalf("balance = %d, want 1000", got)
	}
	client.AssertDatabaseHas("wallet_entries", db.Values{
		"kind": "credit", "amount": int64(1000), "ref": "platform-adjust",
		"note": "Platform · ops@example.com: Offline bank transfer",
	})

	if _, err := wallet.Adjust(ctx, wallet.AdjustInput{
		Kind: wallet.KindDebit, Currency: "CNY", Scale: 100, Amount: 3,
		Reason: "Correction", Actor: "ops@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	if got := balance(t, client, "CNY"); got != 700 {
		t.Fatalf("balance = %d, want 700", got)
	}
}

func TestPlatformAdjustRequiresReason(t *testing.T) {
	client, _ := tests.Seeded(t, "admin@example.com")
	_, err := wallet.Adjust(client.Context(), wallet.AdjustInput{
		Kind: wallet.KindCredit, Currency: "CNY", Scale: 100, Amount: 1, Reason: "  ",
	})
	if err == nil {
		t.Fatal("expected reason required")
	}
}

func TestWalletPageShowsBalancesForPeopleWithAccess(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{Provider: "ocean", Source: "order", SourceID: "3", Amount: 250000, Currency: "vnd"})
	events.Publish(ctx, payments.Paid{Payment: p})

	client.ActingAs(&admin).Get("/wallet").AssertOK().AssertInertia("admin/wallet/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("accounts", 1)
			props.Equals("accounts.0.balance", float64(250000))
			props.Count("entries", 1)
			props.Equals("entries.0.kind", "credit")
		})

	nobody := tests.UserWith(t, client, "nobody@example.com", "settings.view")
	client.ActingAs(&nobody).Get("/wallet").AssertForbidden()
}
