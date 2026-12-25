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

func TestTenantRequestsDepositAndPlatformApproves(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)

	owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", map[string]any{
		"currency": "CNY", "scale": 100, "amount": 50,
		"note": "Offline transfer", "reference": "BANK-1",
	}).AssertRedirect("/admin/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.DepositRequest]().Where("tenant_id", "=", acme.ID).First(platform)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != wallet.DepositPending || row.Amount != 50 || row.Reference != "BANK-1" {
		t.Fatalf("got %#v", row)
	}

	client.ActingAs(&admin).Get(platformURL + "/platform/wallet/deposits").
		AssertOK().
		AssertInertia("platform/wallet/Deposits").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("items.data", 1).Equals("items.data.0.status", "pending")
		})

	client.ActingAs(&admin).PostJSON(platformURL+"/platform/wallet/deposits/"+strconv.FormatInt(row.ID, 10)+"/approval", map[string]any{
		"review_note": "Received",
	}).AssertRedirect("/platform/wallet/deposits")

	row, err = model.Find[wallet.DepositRequest](platform, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != wallet.DepositApproved {
		t.Fatalf("status = %s", row.Status)
	}

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	account, err := model.Query[wallet.Account]().Where("currency", "=", "CNY").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 5000 {
		t.Fatalf("balance = %d, want 5000", account.Balance)
	}

	// Second approve must not double-credit.
	client.ActingAs(&admin).PostJSON(platformURL+"/platform/wallet/deposits/"+strconv.FormatInt(row.ID, 10)+"/approval", map[string]any{
		"review_note": "again",
	}).AssertRedirect("/platform/wallet/deposits")
	account, err = model.Query[wallet.Account]().Where("currency", "=", "CNY").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 5000 {
		t.Fatalf("balance changed after re-approve: %d", account.Balance)
	}
}

func TestTenantCancelsPendingDeposit(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)

	owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", map[string]any{
		"currency": "VND", "scale": 1, "amount": 100000, "note": "wait",
	}).AssertRedirect("/admin/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.DepositRequest]().Where("tenant_id", "=", acme.ID).First(platform)
	if err != nil {
		t.Fatal(err)
	}

	owner.Delete(tests.AcmeURL + "/admin/wallet/deposits/" + strconv.FormatInt(row.ID, 10)).
		AssertRedirect("/admin/wallet")

	row, err = model.Find[wallet.DepositRequest](platform, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != wallet.DepositCancelled {
		t.Fatalf("status = %s", row.Status)
	}
}

func TestPlatformRejectsDepositWithoutCrediting(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := tests.AcmeOwner(t, client)

	owner.PostJSON(tests.AcmeURL+"/admin/wallet/deposits", map[string]any{
		"currency": "CNY", "scale": 100, "amount": 10, "note": "nope",
	}).AssertRedirect("/admin/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.DepositRequest]().Where("tenant_id", "=", acme.ID).First(platform)
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).PostJSON(platformURL+"/platform/wallet/deposits/"+strconv.FormatInt(row.ID, 10)+"/rejection", map[string]any{
		"review_note": "Wrong amount",
	}).AssertRedirect("/platform/wallet/deposits")

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := model.Query[wallet.Account]().Count(tenantCtx); n != 0 {
		t.Fatalf("expected no wallet credit, got %d accounts", n)
	}
}
