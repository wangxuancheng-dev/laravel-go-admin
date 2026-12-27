package wallet_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/modules/media"
	"app/modules/wallet"
	"app/tests"
)

func TestWorkspaceLimitsApplyToReviewedRequestsInWholeUnits(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	ctx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(ctx, wallet.Posting{Currency: "CNY", Scale: 100, Amount: 10000, Key: "seed"}); err != nil {
		t.Fatal(err)
	}

	limits := map[string]any{"currency": "cny", "scale": 100, "deposit_min": 10, "deposit_max": 9, "withdrawal_min": 5, "withdrawal_max": 8}
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/limits", limits).AssertInvalid("deposit_max")
	limits["deposit_max"] = 20
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/limits", limits).AssertRedirect("/admin/wallet")
	for _, tc := range []struct {
		path     string
		min, max int
	}{{"deposits", 10, 20}, {"withdrawals", 5, 8}} {
		path := tests.AcmeURL + "/admin/wallet/" + tc.path
		payload := map[string]any{"currency": "CNY", "scale": 100, "reference": "Bank"}
		for _, amount := range []int{tc.min - 1, tc.max + 1} {
			payload["amount"] = amount
			owner.PostJSON(path, payload).AssertInvalidMessage("amount", "Amount is outside the workspace limits.")
		}
		for _, amount := range []int{tc.min, tc.max} {
			payload["amount"] = amount
			owner.PostJSON(path, payload).AssertRedirect("/admin/wallet")
		}
	}
	limits["deposit_max"] = 0
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/limits", limits).AssertRedirect("/admin/wallet")
	owner.Get(tests.AcmeURL + "/admin/wallet").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Count("limits", 1).Equals("limits.0.deposit_max", 0)
	})
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", map[string]any{"currency": "CNY", "scale": 100, "amount": 40}).AssertRedirect("/admin/wallet")
}

func TestWalletViewDoesNotGrantAccountOrLimitManagement(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com")
	viewer := tests.UserWith(t, client, "viewer@example.com", "wallet.view")
	as := client.ActingAs(&viewer)
	as.Get("/admin/wallet").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Missing("payout_accounts").Missing("limits")
	})
	as.PostJSON("/admin/wallet/limits", map[string]any{}).AssertForbidden()
	as.PostJSON("/admin/wallet/accounts", map[string]any{}).AssertForbidden()
	as.PutJSON("/admin/wallet/accounts/1", map[string]any{}).AssertForbidden()
	as.Delete("/admin/wallet/accounts/1").AssertForbidden()
}

func TestWithdrawalSnapshotsSavedReceivingAccount(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)
	ctx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(ctx, wallet.Posting{Currency: "VND", Scale: 1, Amount: 10000, Key: "seed"}); err != nil {
		t.Fatal(err)
	}
	accountPath := tests.AcmeURL + "/admin/wallet/accounts"
	f := map[string]any{"label": "Payroll", "bank_code": "VN_VCB", "currency": "VND", "account_name": "Owner", "account_no": "00000123", "is_default": true}
	owner.PostJSON(accountPath, f).AssertRedirect("/admin/wallet")
	account, err := model.Query[wallet.PayoutAccount]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	withdraw := map[string]any{"currency": "VND", "scale": 1, "amount": 10, "payout_account_id": account.ID}
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", withdraw).AssertRedirect("/admin/wallet")

	f["label"], f["account_no"] = "Second", "999"
	owner.PostJSON(accountPath, f).AssertRedirect("/admin/wallet")
	original, err := model.Find[wallet.PayoutAccount](ctx, account.ID)
	if err != nil || original.IsDefault {
		t.Fatalf("old default: %#v, %v", original, err)
	}
	path := fmt.Sprintf("%s/%d", accountPath, account.ID)
	f["account_no"], f["is_default"] = "1000", false
	owner.PutJSON(path, f).AssertRedirect("/admin/wallet")
	owner.Delete(path).AssertRedirect("/admin/wallet")
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", withdraw).AssertInvalid("payout_account_id")
	row, err := model.Query[wallet.WithdrawalRequest]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if row.PayoutAccountID == nil || *row.PayoutAccountID != account.ID || row.BankCode != "VN_VCB" || row.AccountName != "Owner" || row.AccountNo.Value != "00000123" || row.Reference.Value != "Vietcombank · Owner · 00000123" {
		t.Fatalf("withdrawal lost its original destination: %#v", row)
	}
	owner.Get(tests.AcmeURL + "/admin/wallet").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) {
		p.Equals("payout_accounts.0.account_no", "999").
			Equals("withdrawals.0.account_no", "00000123").
			Equals("withdrawals.0.reference", "Vietcombank · Owner · 00000123")
	})
}

func TestReceivingAccountsAreEncryptedAtRest(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	ctx := client.Context()
	row := wallet.WithdrawalRequest{
		TenantID: 1, TenantCode: "acme", Currency: "CNY", Amount: 10, Status: wallet.WithdrawalPending,
		AccountNo: crypt.NewEncrypted("970436"), Reference: crypt.NewEncrypted("Bank · 970436"),
	}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	id := row.ID
	for _, column := range []string{"account_no", "reference"} {
		stored, err := db.Table("wallet_withdrawal_requests").WhereEq("id", id).Value[string](ctx, column)
		if err != nil || stored == "" || strings.Contains(stored, "970436") {
			t.Fatalf("%s is stored as %q, %v", column, stored, err)
		}
	}
	row, err := model.Find[wallet.WithdrawalRequest](ctx, id)
	if err != nil || row.AccountNo.Value != "970436" || row.Reference.Value != "Bank · 970436" {
		t.Fatalf("read back %q, %q, %v", row.AccountNo.Value, row.Reference.Value, err)
	}
}

func TestCryptoRequestsRecordTenantProofAndPlatformCanReviewIt(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	ctx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	owner := tests.AcmeOwner(t, client)
	owner.Upload(tests.AcmeURL+"/admin/media", url.Values{"source": {"wallet_deposit"}, "visibility": {"private"}}, webtest.File{Field: "file", Name: "receipt.pdf", Content: []byte("%PDF-1.4\nproof evidence")}).AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	txHash := strings.Repeat("ab", 32)
	form := map[string]any{"currency": "USDT-TRC20", "scale": 1000000, "amount": 2, "proof_media_id": file.ID}
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", form).AssertInvalid("tx_hash")
	form["tx_hash"], form["proof_media_id"] = txHash, file.ID+1
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", form).AssertInvalid("proof_media_id")
	client.AssertDatabaseCount("wallet_deposit_requests", 0)
	form["proof_media_id"] = file.ID
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", form).AssertRedirect("/admin/wallet")
	deposit, err := model.Query[wallet.DepositRequest]().First(client.Context())
	if err != nil || deposit.TxHash != txHash || deposit.ProofMediaID == nil || *deposit.ProofMediaID != file.ID {
		t.Fatalf("deposit: %#v, %v", deposit, err)
	}
	ops := client.ActingAs(&admin)
	path := fmt.Sprintf("%s/platform/wallet/deposits/%d", tests.PlatformURL, deposit.ID)
	ops.Get(fmt.Sprintf("%s/proof/%d", path, file.ID+1)).AssertNotFound()
	ops.Get(fmt.Sprintf("%s/proof/%d", path, file.ID)).AssertOK().AssertSee("proof evidence")
	ops.PostJSON(path+"/approval", map[string]any{}).AssertRedirect("/platform/wallet/deposits")
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", form).AssertInvalid("address")
	form["address"] = "wallet-address"
	owner.PostJSON(tests.AcmeURL+"/admin/wallet/withdrawals", form).AssertRedirect("/admin/wallet")
	withdrawal, err := model.Query[wallet.WithdrawalRequest]().First(client.Context())
	if err != nil || withdrawal.Address != "wallet-address" || withdrawal.ProofMediaID == nil || *withdrawal.ProofMediaID != file.ID {
		t.Fatalf("withdrawal: %#v, %v", withdrawal, err)
	}
	for kind, id := range map[string]int64{"wallet_deposit": deposit.ID, "wallet_withdrawal": withdrawal.ID} {
		usage, err := model.Query[media.MediaUsage]().Where("usable_type", "=", kind).Where("usable_id", "=", id).First(ctx)
		if err != nil || usage.MediaFileID != file.ID {
			t.Fatalf("proof usage: %#v, %v", usage, err)
		}
	}
}

func TestATransferCanBackOnlyOneDepositRequest(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	tests.ProvisionAcme(t, client)
	owner, ops := tests.AcmeOwner(t, client), client.ActingAs(&admin)
	hash := strings.Repeat("ab", 32)
	deposit := func(currency, txHash string) *webtest.Response {
		return owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", map[string]any{
			"currency": currency, "scale": 1000000, "amount": 2, "tx_hash": txHash,
		})
	}
	review := func(action string) {
		t.Helper()
		row, err := model.Query[wallet.DepositRequest]().Where("status", "=", wallet.DepositPending).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		ops.PostJSON(fmt.Sprintf("%s/platform/wallet/deposits/%d/%s", tests.PlatformURL, row.ID, action), map[string]any{}).
			AssertRedirect("/platform/wallet/deposits")
	}

	deposit("USDT-ERC20", "https://etherscan.io/tx/0x"+hash).AssertInvalid("tx_hash")
	deposit("USDT-ERC20", "0x"+hash).AssertRedirect("/admin/wallet")
	deposit("USDT-ERC20", strings.ToUpper(hash)).AssertInvalid("tx_hash")
	review("rejection")
	deposit("USDT-ERC20", hash).AssertRedirect("/admin/wallet")
	review("approval")
	deposit("USDT-ERC20", "0x"+hash).AssertInvalid("tx_hash")

	client.AssertDatabaseCount("wallet_deposit_requests", 2)
	client.AssertDatabaseHas("wallet_deposit_requests", db.Values{"tx_hash": "0x" + hash, "status": wallet.DepositApproved})
}

func TestPlatformRequestQueuesFilterTenantPrefixAndStatus(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	for i, code := range []string{"acme", "acme-east", "beta"} {
		status := "pending"
		if i == 1 {
			status = "rejected"
		}
		if err := model.Create(client.Context(), &wallet.DepositRequest{TenantID: int64(i + 1), TenantCode: code, Currency: "CNY", Amount: 10, Status: status}); err != nil {
			t.Fatal(err)
		}
		if err := model.Create(client.Context(), &wallet.WithdrawalRequest{TenantID: int64(i + 1), TenantCode: code, Currency: "CNY", Amount: 10, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"deposits", "withdrawals"} {
		path := tests.PlatformURL + "/platform/wallet/" + kind
		client.ActingAs(&admin).Get(path + "?q=ac").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) { p.Equals("q", "ac").Count("items.data", 2) })
		client.ActingAs(&admin).Get(path + "?q=ac&status=pending").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) { p.Count("items.data", 1).Equals("items.data.0.tenant_code", "acme") })
		client.ActingAs(&admin).Get(path + "?q=%25").AssertOK().AssertInertiaMatches(func(p *webtest.JSON) { p.Count("items.data", 0) })
	}
}

func TestApprovedRequestsCannotBeCancelled(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 10000, Key: "approval-race-seed",
	}); err != nil {
		t.Fatal(err)
	}
	platform := tenancy.Platform(client.Context())
	deposit := wallet.DepositRequest{
		TenantID: acme.ID, TenantCode: acme.Code,
		Currency: "CNY", Scale: 100, Amount: 10, Status: wallet.DepositPending,
	}
	if err := model.Create(platform, &deposit); err != nil {
		t.Fatal(err)
	}
	withdrawal := wallet.WithdrawalRequest{
		TenantID: acme.ID, TenantCode: acme.Code,
		Currency: "CNY", Scale: 100, Amount: 10, Status: wallet.WithdrawalPending,
	}
	if err := model.Create(platform, &withdrawal); err != nil {
		t.Fatal(err)
	}

	if err := wallet.ApproveDeposit(platform, deposit.ID, "ops@example.com", "received"); err != nil {
		t.Fatal(err)
	}
	if err := wallet.CancelDeposit(tenantCtx, deposit.ID); err == nil {
		t.Fatal("approved deposit was cancelled")
	}
	if err := wallet.ApproveWithdrawal(platform, withdrawal.ID, "ops@example.com", "paid", nil); err != nil {
		t.Fatal(err)
	}
	if err := wallet.CancelWithdrawal(tenantCtx, withdrawal.ID); err == nil {
		t.Fatal("approved withdrawal was cancelled")
	}

	deposit, err = model.Find[wallet.DepositRequest](platform, deposit.ID)
	if err != nil || deposit.Status != wallet.DepositApproved {
		t.Fatalf("deposit status = %s, %v", deposit.Status, err)
	}
	withdrawal, err = model.Find[wallet.WithdrawalRequest](platform, withdrawal.ID)
	if err != nil || withdrawal.Status != wallet.WithdrawalApproved {
		t.Fatalf("withdrawal status = %s, %v", withdrawal.Status, err)
	}
}

func TestClosingAWithdrawalReturnsTheHoldOfAnInterruptedApproval(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	acme := tests.ProvisionAcme(t, client)
	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(tenantCtx, wallet.Posting{
		Currency: "CNY", Scale: 100, Amount: 10000, Key: "interrupted-seed",
	}); err != nil {
		t.Fatal(err)
	}
	platform := tenancy.Platform(client.Context())
	if _, err := db.Exec(platform, `create trigger interrupt_approval before update on wallet_withdrawal_requests
		when new.status = 'approved' begin select raise(abort, 'interrupted'); end`); err != nil {
		t.Fatal(err)
	}
	wantBalance := func(want int64, when string) {
		t.Helper()
		account, err := model.Query[wallet.Account]().Where("currency", "=", "CNY").First(tenantCtx)
		if err != nil {
			t.Fatal(err)
		}
		if account.Balance != want {
			t.Fatalf("balance = %d %s, want %d", account.Balance, when, want)
		}
	}

	for status, closeRequest := range map[string]func(id int64) error{
		wallet.WithdrawalRejected: func(id int64) error {
			return wallet.RejectWithdrawal(platform, id, "ops@example.com", "no")
		},
		wallet.WithdrawalCancelled: func(id int64) error { return wallet.CancelWithdrawal(tenantCtx, id) },
	} {
		row := wallet.WithdrawalRequest{
			TenantID: acme.ID, TenantCode: acme.Code,
			Currency: "CNY", Scale: 100, Amount: 10, Status: wallet.WithdrawalPending,
		}
		if err := model.Create(platform, &row); err != nil {
			t.Fatal(err)
		}
		if err := wallet.ApproveWithdrawal(platform, row.ID, "ops@example.com", "paid", nil); err == nil {
			t.Fatal("approval was not interrupted")
		}
		wantBalance(9000, "after the interrupted approval")
		if err := closeRequest(row.ID); err != nil {
			t.Fatal(err)
		}
		wantBalance(10000, "once "+status)
		if err := closeRequest(row.ID); err == nil {
			t.Fatalf("request was %s twice", status)
		}
		wantBalance(10000, "after closing it again")
		row, err = model.Find[wallet.WithdrawalRequest](platform, row.ID)
		if err != nil || row.Status != status {
			t.Fatalf("status = %s, %v; want %s", row.Status, err, status)
		}
	}
}
