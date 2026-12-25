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

func TestPlatformAdjustsTenantWallet(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	path := "/platform/tenants/" + strconv.FormatInt(acme.ID, 10) + "/wallet"

	client.ActingAs(&admin).Get(platformURL + path).
		AssertOK().
		AssertInertia("platform/tenants/Wallet").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("serving", true).Count("accounts", 0)
		})

	client.ActingAs(&admin).PostJSON(platformURL+path+"/adjustments", map[string]any{
		"kind": "credit", "currency": "CNY", "scale": 100, "amount": 25, "reason": "Goodwill credit",
	}).AssertRedirect(path)

	tenantCtx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	account, err := model.Query[wallet.Account]().Where("currency", "=", "CNY").First(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	if account.Balance != 2500 {
		t.Fatalf("balance = %d, want 2500", account.Balance)
	}
	client.ActingAs(&admin).Get(platformURL + path).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("accounts", 1).Equals("accounts.0.balance", float64(2500)).Count("entries", 1)
	})

	client.ActingAs(&admin).PostJSON(platformURL+path+"/adjustments", map[string]any{
		"kind": "debit", "currency": "CNY", "scale": 100, "amount": 26, "reason": "Too much",
	}).AssertInvalid("amount")

	nobody := tests.UserWith(t, client, "viewer-wallet@example.com", "wallet.view")
	client.ActingAs(&nobody).Get(platformURL + path).AssertOK()
	client.ActingAs(&nobody).PostJSON(platformURL+path+"/adjustments", map[string]any{
		"kind": "debit", "currency": "CNY", "scale": 100, "amount": 1, "reason": "Nope",
	}).AssertForbidden()
}

func TestPlatformWalletForbiddenWithoutPermission(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	nobody := tests.UserWith(t, client, "no-wallet@example.com", "platform.tenants.view")
	path := platformURL + "/platform/tenants/" + strconv.FormatInt(acme.ID, 10) + "/wallet"
	client.ActingAs(&nobody).Get(path).AssertForbidden()
}
