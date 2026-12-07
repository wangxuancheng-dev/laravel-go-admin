package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/modules/wallet"
	"app/tests"
)

func TestTenantRequestsWithdrawalAndPlatformApproves(t *testing.T) {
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

	owner.PostJSON(tests.AcmeURL+"/wallet/withdrawals", map[string]any{
		"currency": "CNY", "scale": 100, "amount": 20,
		"note": "Cash out", "reference": "招商银行 · Owner · 6222",
	}).AssertRedirect("/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.WithdrawalRequest]().Where("tenant_id", "=", acme.ID).First(platform)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != wallet.WithdrawalPending || row.Amount != 20 {
		t.Fatalf("got %#v", row)
	}

	client.ActingAs(&admin).Get(platformURL+"/platform/wallet/withdrawals").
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

	owner.PostJSON(tests.AcmeURL+"/wallet/withdrawals", map[string]any{
		"currency": "CNY", "scale": 100, "amount": 20,
		"note": "too much", "reference": "招商银行 · Owner · 6222",
	}).AssertInvalid("amount")
}

func TestPlatformRejectsWithdrawalWithoutDebiting(t *testing.T) {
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

	owner.PostJSON(tests.AcmeURL+"/wallet/withdrawals", map[string]any{
		"currency": "VND", "scale": 1, "amount": 40000,
		"note": "hold", "reference": "Vietcombank · Owner · 9704",
	}).AssertRedirect("/wallet")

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
