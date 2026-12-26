package feature_test

import (
	"fmt"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/modules/approvals"
	"app/modules/payments"
	"app/modules/settings"
	"app/modules/wallet"
	"app/tests"
)

func TestApprovalsNeedASecondPersonToTurnOn(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.PutJSON("/admin/settings/approvals", map[string]any{"required": true}).AssertInvalid("required")
	client.AssertDatabaseMissing("settings", db.Values{"key": approvals.KeyRequired})

	second := tests.UserWith(t, client, "second@example.com", "payments.manage")
	client.ActingAs(&second).PutJSON("/admin/settings/approvals", map[string]any{"required": true}).AssertForbidden()
	client.ActingAs(&admin).PutJSON("/admin/settings/approvals", map[string]any{"required": true}).AssertRedirect("/admin/settings")
	client.AssertDatabaseHas("settings", db.Values{"key": approvals.KeyRequired, "value": "1"})
}

func TestARefundWaitsForAnotherPerson(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	second := tests.UserWith(t, client, "second@example.com", "payments.manage")
	outsider := tests.UserWith(t, client, "outsider@example.com", "payments.view")
	if err := settings.Put(ctx, approvals.KeyRequired, "1"); err != nil {
		t.Fatal(err)
	}
	p := paidPayment(t, ctx, fakePayProvider, 1000)
	refundURL := fmt.Sprintf("/admin/payments/%d/refund", p.ID)
	refunded := func(want int64) {
		t.Helper()
		if got, err := payments.RefundedAmount(ctx, p.ID); err != nil || got != want {
			t.Fatalf("refunded %d, want %d, err %v", got, want, err)
		}
	}
	path := func(suffix string) string {
		t.Helper()
		req, err := model.Query[approvals.Approval]().OrderByDesc("id").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("/admin/approvals/%d%s", req.ID, suffix)
	}

	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"amount": 11, "manual": true}).AssertInvalid("amount")
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"manual": true, "reason": "late"}).AssertRedirect("/admin/payments")
	refunded(0)
	client.AssertDatabaseHas("notifications", db.Values{"user_id": second.ID, "type": approvals.NotifyRequested, "href": "/approvals"})

	// One request at a time for a payment, and approvals stay on while it waits.
	client.ActingAs(&second).PostJSON(refundURL, map[string]any{"manual": true}).AssertRedirect("/admin/payments")
	client.AssertDatabaseCount("approvals", 1)
	client.ActingAs(&admin).PutJSON("/admin/settings/approvals", map[string]any{"required": false}).AssertInvalid("required")

	// Neither the requester nor someone without the permission decides.
	client.ActingAs(&admin).PostJSON(path("/approval"), nil).AssertRedirect("/admin/approvals")
	client.ActingAs(&outsider).PostJSON(path("/approval"), nil).AssertForbidden()
	client.ActingAs(&second).Delete(path("")).AssertForbidden()
	refunded(0)

	client.ActingAs(&second).Get("/admin/approvals").AssertOK().AssertInertia("admin/approvals/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("items.data", 1).
				Equals("items.data.0.summary", "Record a refund of 10 VND already sent for payment #"+strconv.FormatInt(p.ID, 10)).
				Equals("items.data.0.mine", false)
		})

	// Rejected, asked again, approved; approving twice refunds once.
	client.ActingAs(&second).PostJSON(path("/rejection"), nil).AssertRedirect("/admin/approvals")
	refunded(0)
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"amount": 4, "manual": true}).AssertRedirect("/admin/payments")
	client.ActingAs(&second).PostJSON(path("/approval"), nil).AssertRedirect("/admin/approvals")
	client.ActingAs(&second).PostJSON(path("/approval"), nil).AssertRedirect("/admin/approvals")
	refunded(400)
	client.AssertDatabaseHas("payment_refunds", db.Values{"payment_id": p.ID, "user_id": admin.ID, "amount": int64(400)})
	client.AssertDatabaseHas("notifications", db.Values{"user_id": admin.ID, "type": approvals.NotifyDecided, "href": "/approvals"})

	// A request that can't be carried out says so instead of passing as done.
	client.ActingAs(&admin).PostJSON(refundURL, map[string]any{"manual": true}).AssertRedirect("/admin/payments")
	if _, err := payments.RefundPayment(ctx, payments.RefundInput{PaymentID: p.ID, Amount: 100, Manual: true}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&second).PostJSON(path("/approval"), nil).AssertRedirect("/admin/approvals")
	refunded(500)
	client.AssertDatabaseCount("approvals", 3)
	client.AssertDatabaseHas("approvals", db.Values{"status": approvals.StatusFailed})
}

func TestNobodyDecidesWhileSignedInAsSomeoneElse(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	second := tests.UserWith(t, client, "second@example.com", "payments.manage")
	if err := settings.Put(ctx, approvals.KeyRequired, "1"); err != nil {
		t.Fatal(err)
	}
	p := paidPayment(t, ctx, fakePayProvider, 1000)
	client.ActingAs(&admin).PostJSON(fmt.Sprintf("/admin/payments/%d/refund", p.ID), map[string]any{"manual": true}).AssertRedirect("/admin/payments")

	client.ActingAs(&second).WithSession(map[string]any{"impersonating": map[string]any{"operator_id": 1}}).
		PostJSON("/admin/approvals/1/approval", nil).AssertRedirect("/admin/approvals")
	client.AssertDatabaseHas("approvals", db.Values{"status": approvals.StatusPending})
	client.AssertDatabaseCount("payment_refunds", 0)
}

func TestWalletAdjustmentsAndWithdrawalsWaitForAnotherOperator(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	ctx := client.Context()
	second := tests.UserWith(t, client, "second@example.com", "wallet.view", "wallet.manage")
	client.ActingAs(&admin).PutJSON(platformURL+"/platform/settings/approvals", map[string]any{"required": true}).AssertRedirect("/platform/settings")
	tenantCtx, err := tenancy.Enter(ctx, acme)
	if err != nil {
		t.Fatal(err)
	}
	entries := func(want int) {
		t.Helper()
		if n, err := model.Query[wallet.Entry]().Count(tenantCtx); err != nil || n != want {
			t.Fatalf("%d ledger entries, want %d, err %v", n, want, err)
		}
	}
	approve := func(id int) {
		t.Helper()
		client.ActingAs(&admin).PostJSON(fmt.Sprintf("%s/platform/approvals/%d/approval", platformURL, id), nil).AssertRedirect("/platform/approvals")
		entries(id - 1) // the requester can't approve
		client.ActingAs(&second).PostJSON(fmt.Sprintf("%s/platform/approvals/%d/approval", platformURL, id), nil).AssertRedirect("/platform/approvals")
		entries(id)
	}

	walletPath := fmt.Sprintf("/platform/tenants/%d/wallet", acme.ID)
	client.ActingAs(&admin).PostJSON(platformURL+walletPath+"/adjustments", map[string]any{
		"kind": "credit", "currency": "CNY", "scale": 100, "amount": 25, "reason": "Goodwill",
	}).AssertRedirect(walletPath)
	approve(1)

	row, err := wallet.RequestWithdrawal(tenantCtx, wallet.WithdrawalInput{Currency: "CNY", Scale: 100, Amount: 10, Reference: "Bank"})
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).PostJSON(fmt.Sprintf("%s/platform/wallet/withdrawals/%d/approval", platformURL, row.ID), map[string]any{}).
		AssertRedirect("/platform/wallet/withdrawals")
	client.AssertDatabaseHas("wallet_withdrawal_requests", db.Values{"id": row.ID, "status": wallet.WithdrawalPending})
	approve(2)
	client.AssertDatabaseHas("wallet_withdrawal_requests", db.Values{"id": row.ID, "status": wallet.WithdrawalApproved, "reviewed_by": second.Email})
}
