package wallet

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/modules/approvals"
)

const (
	actionAdjust   = "wallet.adjust"
	actionWithdraw = "wallet.withdrawal"
)

func init() {
	approvals.RegisterAction(approvals.Action{
		Name: actionAdjust, Label: i18n.Key("Wallet adjustment"), Scope: module.Platform,
		Permission: "wallet.manage", Run: runAdjust,
	})
	approvals.RegisterAction(approvals.Action{
		Name: actionWithdraw, Label: i18n.Key("Withdrawal"), Scope: module.Platform,
		Permission: "wallet.manage", Run: runWithdrawal,
	})
}

type adjustPayload struct {
	TenantID int64      `json:"tenant_id"`
	Form     adjustForm `json:"form"`
}

func adjustSummary(tenant models.Tenant, form adjustForm) i18n.Text {
	amount := strconv.FormatInt(form.Amount, 10) + " " + strings.ToUpper(form.Currency)
	if form.Kind == KindDebit {
		return i18n.Key("Take :amount from the wallet of :tenant", "amount", amount, "tenant", tenant.Code)
	}
	return i18n.Key("Add :amount to the wallet of :tenant", "amount", amount, "tenant", tenant.Code)
}

func runAdjust(ctx context.Context, req approvals.Approval) error {
	var in adjustPayload
	if err := req.Decode(&in); err != nil {
		return err
	}
	tenant, err := model.Find[models.Tenant](ctx, in.TenantID)
	if err != nil {
		return err
	}
	if !tenant.IsServing() {
		return i18n.NewError("Tenant wallet is only available while the tenant is ready.")
	}
	tenantCtx, err := tenancy.Enter(ctx, tenant)
	if err != nil {
		return err
	}
	_, err = Adjust(tenantCtx, in.Form.input(req.Requester+", "+req.Decider, "approval:"+strconv.FormatInt(req.ID, 10)))
	return refused(err)
}

type withdrawalPayload struct {
	ID              int64  `json:"id"`
	ReviewNote      string `json:"review_note"`
	PayoutProductID *int64 `json:"payout_product_id"`
}

// holdWithdrawal keeps an approval for a second operator when the platform
// asks for one.
func holdWithdrawal(r *web.Request, row WithdrawalRequest, form withdrawalReviewForm) (bool, error) {
	if row.Status != WithdrawalPending {
		return false, i18n.NewError("This withdrawal request has already been handled.")
	}
	amount := strconv.FormatInt(row.Amount, 10) + " " + row.Currency
	summary := i18n.Key("Withdrawal #:id: :amount for :tenant", "id", strconv.FormatInt(row.ID, 10), "amount", amount, "tenant", row.TenantCode)
	if form.PayoutProductID != nil {
		summary = i18n.Key("Withdrawal #:id: pay out :amount for :tenant", "id", strconv.FormatInt(row.ID, 10), "amount", amount, "tenant", row.TenantCode)
	}
	return approvals.Hold(r, approvals.Approval{
		Action: actionWithdraw, Subject: withdrawalRef(row.ID), Summary: summary, Reason: form.ReviewNote,
		Href: tenancy.Path(r, "/wallet/withdrawals?q="+url.QueryEscape(row.TenantCode)+"&status="+WithdrawalPending),
	}, withdrawalPayload{ID: row.ID, ReviewNote: form.ReviewNote, PayoutProductID: form.PayoutProductID})
}

func runWithdrawal(ctx context.Context, req approvals.Approval) error {
	var in withdrawalPayload
	if err := req.Decode(&in); err != nil {
		return err
	}
	return refused(ApproveWithdrawal(ctx, in.ID, req.Decider, in.ReviewNote, in.PayoutProductID))
}
