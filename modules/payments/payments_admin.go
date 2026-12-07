package payments

import (
	"errors"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
)

const paymentListLimit = 100

type paymentRow struct {
	ID          int64      `json:"id"`
	Provider    string     `json:"provider"`
	Source      string     `json:"source"`
	SourceID    string     `json:"source_id"`
	Status      string     `json:"status"`
	Amount      int64      `json:"amount"`
	Currency    string     `json:"currency"`
	Scale       int64      `json:"scale"`
	Refunded    int64      `json:"refunded"`
	PaidAt      *time.Time `json:"paid_at"`
	CreatedAt   time.Time  `json:"created_at"`
	CanRefund   bool       `json:"can_refund"`
	RefundOnAPI bool       `json:"refund_on_api"`
}

// PaymentIndex lists the workspace's payments with what has been refunded.
func PaymentIndex(r *web.Request) *web.Response {
	status := r.URL.Query().Get("status")
	query := model.Query[Payment]().OrderByDesc("id").Limit(paymentListLimit)
	if status != "" {
		query = query.Where("status", "=", status)
	}
	payments, err := query.Get(r)
	if err != nil {
		return web.Fail(err)
	}
	ids := make([]int64, 0, len(payments))
	for _, p := range payments {
		ids = append(ids, p.ID)
	}
	refunded := map[int64]int64{}
	if len(ids) > 0 {
		refunds, err := model.Query[Refund]().WhereIn("payment_id", ids).WhereNe("status", RefundFailed).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, refund := range refunds {
			refunded[refund.PaymentID] += refund.Amount
		}
	}
	rows := make([]paymentRow, 0, len(payments))
	for _, p := range payments {
		rows = append(rows, paymentRow{
			ID: p.ID, Provider: p.Provider, Source: p.Source, SourceID: p.SourceID,
			Status: p.Status, Amount: p.Amount, Currency: p.Currency,
			Scale: DefaultAmountScale(p.Provider), Refunded: refunded[p.ID],
			PaidAt: p.PaidAt, CreatedAt: p.CreatedAt,
			CanRefund:   p.Status == StatusPaid && refunded[p.ID] < p.Amount,
			RefundOnAPI: CanRefundThrough(p.Provider),
		})
	}
	return inertia.Render("admin/payments/Index", inertia.Props{
		"payments": rows,
		"status":   status,
	})
}

type refundForm struct {
	// Amount is in whole currency units; zero refunds what is left.
	Amount int64  `json:"amount"`
	Reason string `json:"reason"`
	Manual bool   `json:"manual"`
}

func (f *refundForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Amount, rule.Min(0)),
		rule.Field(&f.Reason, rule.Max(500)),
	)
}

// RefundStore returns money for one payment: POST /payments/{payment}/refund.
func RefundStore(r *web.Request) *web.Response {
	payment, err := model.FromRoute[Payment](r, "payment")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[refundForm]()
	if err != nil {
		return web.Fail(err)
	}
	in := RefundInput{
		PaymentID: payment.ID,
		Amount:    ScaleAmount(form.Amount, DefaultAmountScale(payment.Provider)),
		Reason:    form.Reason,
		Manual:    form.Manual,
	}
	if user := authz.User(r); user != nil {
		in.UserID = user.ID
	}
	if _, err := RefundPayment(r, in); err != nil {
		if errors.Is(err, ErrRefundAmount) {
			return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "amount", Messages: []string{"Enter an amount up to what is left to refund."}}}})
		}
		inertia.Flash(r, "error", "Refund failed: "+err.Error())
		return web.Redirect(tenancyPath(r, "/payments"))
	}
	inertia.Flash(r, "status", "Refund recorded.")
	return web.Redirect(tenancyPath(r, "/payments"))
}

// ReconcileStore asks channels about payments whose callback never arrived:
// POST /payments/reconcile.
func ReconcileStore(r *web.Request) *web.Response {
	result, err := ReconcilePending(r, 10*time.Minute, paymentListLimit)
	if err != nil {
		return web.Fail(err)
	}
	switch {
	case result.Checked == 0:
		inertia.Flash(r, "status", "No pending payments to check.")
	case result.Failed > 0:
		inertia.Flash(r, "error", "Updated "+formatInt64(int64(result.Updated))+" of "+formatInt64(int64(result.Checked))+" pending payments; "+formatInt64(int64(result.Failed))+" could not be checked.")
	default:
		inertia.Flash(r, "status", "Updated "+formatInt64(int64(result.Updated))+" of "+formatInt64(int64(result.Checked))+" pending payments.")
	}
	return web.Redirect(tenancyPath(r, "/payments"))
}
