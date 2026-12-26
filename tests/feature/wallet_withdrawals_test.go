package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/events"
	"app/internal/tenancy"
	"app/modules/payments"
	"app/modules/wallet"
	"app/tests"
)

func TestTenantRequestsWithdrawalAndPlatformApproves(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 5000, Key: "seed-withdraw", Ref: "seed", Note: "seed",
	}); err != nil {
		t.Fatal(err)
	}

	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", map[string]any{
		"currency": "CNY", "scale": 100, "amount": 20,
		"note": "Cash out", "reference": "招商银行 · Owner · 6222",
	}).AssertRedirect("/admin/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.WithdrawalRequest]().Where("tenant_id", "=", acme.ID).First(platform)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != wallet.WithdrawalPending || row.Amount != 20 {
		t.Fatalf("got %#v", row)
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/wallet/withdrawals").
		AssertOK().
		AssertInertia("platform/wallet/Withdrawals").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("items.data", 1).Equals("items.data.0.status", "pending")
		})

	client.ActingAs(&admin).PostJSON(platformURL+"/platform/wallet/withdrawals/"+strconv.FormatInt(row.ID, 10)+"/approval", map[string]any{
		"review_note": "Paid out",
	}).AssertRedirect("/platform/wallet/withdrawals")

	account, err := model.Query[wallet.Account]().Where("currency", "=", "CNY").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 3000 {
		t.Fatalf("balance = %d, want 3000", account.Balance)
	}
}

func TestWithdrawalRejectsWhenBalanceTooLow(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 500, Key: "seed-low", Ref: "seed", Note: "seed",
	}); err != nil {
		t.Fatal(err)
	}

	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", map[string]any{
		"currency": "CNY", "scale": 100, "amount": 20,
		"note": "too much", "reference": "招商银行 · Owner · 6222",
	}).AssertInvalid("amount")
}

func TestPlatformApprovesWithdrawalWithChannelPayout(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	product := seedFakePayPayoutProduct(t, client)

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 1, Amount: 100000, Key: "seed-payout", Ref: "seed", Note: "seed",
	}); err != nil {
		t.Fatal(err)
	}
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/accounts", map[string]any{
		"label": "Payroll", "bank_code": "VN_VCB", "currency": "VND",
		"account_name": "Owner", "account_no": "970436", "is_default": true,
	}).AssertRedirect("/admin/wallet")
	account, err := model.Query[wallet.PayoutAccount]().First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}

	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", map[string]any{
		"currency": "VND", "scale": 1, "amount": 40000,
		"payout_account_id": account.ID,
	}).AssertRedirect("/admin/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.WithdrawalRequest]().Where("tenant_id", "=", acme.ID).First(platform)
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/wallet/withdrawals").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Has("payout_products")
		})

	client.ActingAs(&admin).PostJSON(platformURL+"/platform/wallet/withdrawals/"+strconv.FormatInt(row.ID, 10)+"/approval", map[string]any{
		"review_note":       "Sent via channel",
		"payout_product_id": product.ID,
	}).AssertRedirect("/platform/wallet/withdrawals")

	updated, err := model.Find[wallet.WithdrawalRequest](platform, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != wallet.WithdrawalApproved || updated.PayoutID == nil {
		t.Fatalf("got status=%s payout_id=%v", updated.Status, updated.PayoutID)
	}
	client.AssertDatabaseHas("payouts", db.Values{
		"id": *updated.PayoutID, "source": "wallet_withdrawal", "idempotency_key": "withdrawal:" + strconv.FormatInt(row.ID, 10),
	})
	bal, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if bal.Balance != 60000 {
		t.Fatalf("balance = %d, want 60000 after approve reserves the withdrawal", bal.Balance)
	}
	payout, err := model.Find[payments.Payout](platform, *updated.PayoutID)
	if err != nil {
		t.Fatal(err)
	}
	events.Publish(platform, payments.PayoutSucceedEvent{Payout: payout})
	bal, err = model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if bal.Balance != 60000 {
		t.Fatalf("balance = %d, want still 60000 after succeed (hold already posted)", bal.Balance)
	}
}

func TestPlatformRejectsWithdrawalWithoutDebiting(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 1, Amount: 100000, Key: "seed-vnd", Ref: "seed", Note: "seed",
	}); err != nil {
		t.Fatal(err)
	}

	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", map[string]any{
		"currency": "VND", "scale": 1, "amount": 40000,
		"note": "hold", "reference": "Vietcombank · Owner · 9704",
	}).AssertRedirect("/admin/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.WithdrawalRequest]().Where("tenant_id", "=", acme.ID).First(platform)
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).PostJSON(platformURL+"/platform/wallet/withdrawals/"+strconv.FormatInt(row.ID, 10)+"/rejection", map[string]any{
		"review_note": "Need more docs",
	}).AssertRedirect("/platform/wallet/withdrawals")

	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 100000 {
		t.Fatalf("balance = %d, want unchanged 100000", account.Balance)
	}
}

func TestWithdrawalApprovedAgainAfterAFailedPayoutDebitsAgain(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	product := seedFakePayPayoutProduct(t, client)
	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "VND", Scale: 1, Amount: 100000, Key: "seed-retry", Ref: "seed", Note: "seed",
	}); err != nil {
		t.Fatal(err)
	}
	platform := tenancy.Platform(client.Context())
	row := wallet.WithdrawalRequest{
		TenantID: acme.ID, TenantCode: acme.Code, Currency: "VND", Scale: 1, Amount: 40000,
		BankCode: "VN_VCB", AccountName: "Owner", AccountNo: crypt.NewEncrypted("970436"), Status: wallet.WithdrawalPending,
	}
	if err := model.Create(platform, &row); err != nil {
		t.Fatal(err)
	}

	approve := func() payments.Payout {
		t.Helper()
		client.ActingAs(&admin).PostJSON(platformURL+"/platform/wallet/withdrawals/"+strconv.FormatInt(row.ID, 10)+"/approval", map[string]any{
			"payout_product_id": product.ID,
		}).AssertRedirect("/platform/wallet/withdrawals")
		approved, err := model.Find[wallet.WithdrawalRequest](platform, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		if approved.Status != wallet.WithdrawalApproved || approved.PayoutID == nil {
			t.Fatalf("got status=%s payout_id=%v", approved.Status, approved.PayoutID)
		}
		payout, err := model.Find[payments.Payout](platform, *approved.PayoutID)
		if err != nil {
			t.Fatal(err)
		}
		return payout
	}
	wantBalance := func(want int64, when string) {
		t.Helper()
		account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(tenantCtx)
		if err != nil {
			t.Fatal(err)
		}
		if account.Balance != want {
			t.Fatalf("balance = %d %s, want %d", account.Balance, when, want)
		}
	}

	for range 2 {
		payout := approve()
		wantBalance(60000, "after approval")
		if err := model.Update(platform, &payout, db.Values{"status": payments.PayoutFailed}); err != nil {
			t.Fatal(err)
		}
		events.Publish(platform, payments.PayoutFailedEvent{Payout: payout})
		events.Publish(platform, payments.PayoutFailedEvent{Payout: payout})
		wantBalance(100000, "after the channel failed")
	}
	payout := approve()
	events.Publish(platform, payments.PayoutSucceedEvent{Payout: payout})
	events.Publish(platform, payments.PayoutSucceedEvent{Payout: payout})
	wantBalance(60000, "after the payout went through")
}
