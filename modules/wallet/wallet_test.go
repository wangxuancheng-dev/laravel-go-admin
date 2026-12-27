package wallet_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/events"
	"app/internal/tenancy"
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
	if p.AmountScale <= 0 {
		p.AmountScale = payments.DefaultAmountScale(p.Provider)
	}
	p.IdempotencyKey = fmt.Sprintf("%s-%s", t.Name(), p.Source)
	if err := model.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestAPaidCollectCreditsTheWalletOnceAndTheFeeDebitsIt(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{
		Provider: "alipay", Source: "order", SourceID: "1", Amount: 1000000, Currency: "vnd",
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
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{Provider: "alipay", Source: "billing", SourceID: "pro", Amount: 50000, Currency: "vnd"})

	events.Publish(ctx, payments.Paid{Payment: p})

	client.AssertDatabaseCount("wallet_entries", 0)
}

func TestAFinishedPayoutAndARefundDebitTheWallet(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{Provider: "alipay", Source: "order", SourceID: "2", Amount: 1000000, Currency: "vnd"})
	events.Publish(ctx, payments.Paid{Payment: p})
	payout := payments.Payout{
		ID: 7, Provider: "alipay", Source: "withdrawal", SourceID: "9",
		Amount: 300000, AmountScale: p.AmountScale, Currency: "vnd",
	}

	events.Publish(ctx, payments.PayoutSucceedEvent{Payout: payout})
	events.Publish(ctx, payments.PayoutSucceedEvent{Payout: payout})
	events.Publish(ctx, payments.Refunded{Payment: p, Refund: payments.Refund{ID: 3, Amount: 100000, Status: payments.RefundSucceeded}})
	events.Publish(ctx, payments.Refunded{Payment: p, Refund: payments.Refund{ID: 4, Amount: 50000, Status: payments.RefundFailed}})

	if got := balance(t, client, "VND"); got != 600000 {
		t.Fatalf("balance = %d, want 1,000,000 - 300,000 payout - 100,000 refund", got)
	}
}

func TestARefundIsRecordedAfterTheMoneyWasWithdrawn(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{Provider: "alipay", Source: "order", SourceID: "2", Amount: 1000, Currency: "vnd"})
	events.Publish(ctx, payments.Paid{Payment: p})
	if _, err := wallet.Debit(ctx, wallet.Posting{Currency: "VND", Scale: p.AmountScale, Amount: 900, Key: "spent"}); err != nil {
		t.Fatal(err)
	}

	if _, err := payments.RefundPayment(ctx, payments.RefundInput{PaymentID: p.ID, Amount: 400, Manual: true}); err != nil {
		t.Fatal(err)
	}
	if got := balance(t, client, "VND"); got != -300 {
		t.Fatalf("balance = %d, want the 300 the workspace now owes", got)
	}
}

func TestAccountsKeepChannelUnitsApart(t *testing.T) {
	t.Parallel()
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

func TestAnAccountWithEntriesCannotBeDeleted(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	if _, err := wallet.Credit(ctx, wallet.Posting{Currency: "CNY", Scale: 100, Amount: 500, Key: "a"}); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Table("wallet_accounts").WhereEq("currency", "CNY").Delete(ctx); err == nil {
		t.Fatal("deleting the account must fail while it has entries")
	}
	client.AssertDatabaseCount("wallet_entries", 1)
}

func TestDebitRefusesInsufficientBalance(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	if _, err := wallet.Credit(ctx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 500, Key: "insufficient-seed",
	}); err != nil {
		t.Fatal(err)
	}

	posted, err := wallet.Debit(ctx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 501, Key: "insufficient-debit",
	})
	if !errors.Is(err, wallet.ErrInsufficientBalance) {
		t.Fatalf("error = %v, want insufficient balance", err)
	}
	if posted {
		t.Fatal("insufficient debit reported as posted")
	}
	if got := balance(t, client, "CNY"); got != 500 {
		t.Fatalf("balance = %d, want unchanged 500", got)
	}
	client.AssertDatabaseMissing("wallet_entries", db.Values{"key": "insufficient-debit"})
}

func TestReverseUndoesADebitKey(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	if _, err := wallet.Credit(ctx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 1000, Key: "reverse-seed",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Debit(ctx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 400, Key: "reverse-debit",
	}); err != nil {
		t.Fatal(err)
	}
	if err := wallet.Reverse(ctx, "reverse-debit"); err != nil {
		t.Fatal(err)
	}
	if got := balance(t, client, "CNY"); got != 1000 {
		t.Fatalf("balance = %d, want 1000", got)
	}
	client.AssertDatabaseMissing("wallet_entries", db.Values{"key": "reverse-debit"})
	if err := wallet.Reverse(ctx, "reverse-debit"); err != nil {
		t.Fatal(err)
	}
}

func TestWalletWithdrawalPayoutDebitsTenantOnce(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 1, Amount: 100000, Key: "payout-seed",
	}); err != nil {
		t.Fatal(err)
	}

	platform := tenancy.Platform(client.Context())
	payout := payments.Payout{
		Provider: "alipay", Source: "wallet_withdrawal", Amount: 40000, Currency: "VND",
		Metadata: fmt.Sprintf(`{"tenant_id":"%d"}`, acme.ID), IdempotencyKey: "payout",
	}
	if err := model.Create(platform, &payout); err != nil {
		t.Fatal(err)
	}
	row := wallet.WithdrawalRequest{
		TenantID: acme.ID, TenantCode: acme.Code,
		Currency: "VND", Scale: 1, Amount: 40000,
		Status: wallet.WithdrawalApproved, PayoutID: &payout.ID,
	}
	if err := model.Create(platform, &row); err != nil {
		t.Fatal(err)
	}
	payout.SourceID = fmt.Sprint(row.ID)

	events.Publish(platform, payments.PayoutSucceedEvent{Payout: payout})
	events.Publish(platform, payments.PayoutSucceedEvent{Payout: payout})

	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 60000 {
		t.Fatalf("balance = %d, want one 40000 debit", account.Balance)
	}
	key := fmt.Sprintf("withdrawal:%d", row.ID)
	if count, err := model.Query[wallet.Entry]().Where("key", "=", key).Count(tenantCtx); err != nil || count != 1 {
		t.Fatalf("withdrawal entries = %d, %v", count, err)
	}
	if count, err := model.Query[wallet.Entry]().Where("key", "=", "payout:71:succeed").Count(tenantCtx); err != nil || count != 0 {
		t.Fatalf("generic payout entries = %d, %v", count, err)
	}
}

func TestPlatformPayoutEventDebitsMetadataTenant(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 1, Amount: 100000, Key: "generic-payout-seed",
	}); err != nil {
		t.Fatal(err)
	}

	events.Publish(tenancy.Platform(client.Context()), payments.PayoutSucceedEvent{Payout: payments.Payout{
		ID: 73, Provider: "alipay", Source: "order", SourceID: "8",
		Amount: 30000, AmountScale: 1, Currency: "VND",
		Metadata: fmt.Sprintf(`{"tenant_id":"%d"}`, acme.ID),
	}})

	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 70000 {
		t.Fatalf("balance = %d, want tenant payout debit 70000", account.Balance)
	}
}

func TestFailedWalletWithdrawalPayoutReturnsRequestToPending(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	platform := tenancy.Platform(client.Context())
	payout := payments.Payout{Provider: "alipay", Source: "wallet_withdrawal", Amount: 40000, Currency: "VND", IdempotencyKey: "payout"}
	if err := model.Create(platform, &payout); err != nil {
		t.Fatal(err)
	}
	row := wallet.WithdrawalRequest{
		TenantID: acme.ID, TenantCode: acme.Code,
		Currency: "VND", Scale: 1, Amount: 40000,
		Status: wallet.WithdrawalApproved, PayoutID: &payout.ID,
		ReviewedBy: "ops@example.com", ReviewNote: "sent",
	}
	if err := model.Create(platform, &row); err != nil {
		t.Fatal(err)
	}

	payout.SourceID = fmt.Sprint(row.ID)
	events.Publish(platform, payments.PayoutFailedEvent{Payout: payout})

	row, err := model.Find[wallet.WithdrawalRequest](platform, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != wallet.WithdrawalPending || row.PayoutID != nil {
		t.Fatalf("status = %s, payout_id = %v", row.Status, row.PayoutID)
	}
}

func TestPlatformAdjustCreditsAndDebitsWithActorNote(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	_, err := wallet.Adjust(client.Context(), wallet.AdjustInput{
		Kind: wallet.KindCredit, Currency: "CNY", Scale: 100, Amount: 1, Reason: "  ",
	})
	if err == nil {
		t.Fatal("expected reason required")
	}
}

func TestWalletPageShowsBalancesForPeopleWithAccess(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	ctx := client.Context()
	p := payment(t, ctx, payments.Payment{Provider: "alipay", Source: "order", SourceID: "3", Amount: 250000, Currency: "vnd"})
	events.Publish(ctx, payments.Paid{Payment: p})

	client.ActingAs(&admin).Get("/admin/wallet").AssertOK().AssertInertia("admin/wallet/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("accounts", 1)
			props.Equals("accounts.0.balance", float64(250000))
			props.Count("entries", 1)
			props.Equals("entries.0.kind", "credit")
		})

	nobody := tests.UserWith(t, client, "nobody@example.com", "settings.view")
	client.ActingAs(&nobody).Get("/admin/wallet").AssertForbidden()
}
