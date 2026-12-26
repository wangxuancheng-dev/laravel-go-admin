package payments

import (
	"errors"
	"strings"
	"time"

	"go.laravel.com/lang"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/module"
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
		scale := p.AmountScale
		if scale <= 0 {
			scale = DefaultAmountScale(p.Provider)
		}
		rows = append(rows, paymentRow{
			ID: p.ID, Provider: p.Provider, Source: p.Source, SourceID: p.SourceID,
			Status: p.Status, Amount: p.Amount, Currency: p.Currency,
			Scale: scale, Refunded: refunded[p.ID],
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
		Amount:    ScaleAmount(form.Amount, paymentAmountScale(payment)),
		Reason:    form.Reason,
		Manual:    form.Manual,
	}
	if user := authz.User(r); user != nil {
		in.UserID = user.ID
	}
	refund, err := RefundPayment(r, in)
	if err != nil {
		if errors.Is(err, ErrRefundAmount) {
			return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "amount", Messages: []string{lang.Get(r, "Enter an amount up to what is left to refund.")}}}})
		}
		message := "Refund failed: :detail"
		if refund.Status == RefundSucceeded || refund.Status == RefundPending {
			message = "The refund went through, so don't repeat it, but recording it failed: :detail"
		}
		i18n.Flash(r, "error", message, "detail", err.Error())
		return web.Redirect(tenancyPath(r, "/payments"))
	}
	if refund.Status == RefundPending && refund.Error != "" {
		i18n.Flash(r, "status", "The channel hasn't confirmed this refund yet, so don't repeat it. It is asked again every few minutes.")
		return web.Redirect(tenancyPath(r, "/payments"))
	}
	i18n.Flash(r, "status", "Refund recorded.")
	return web.Redirect(tenancyPath(r, "/payments"))
}

func paymentAmountScale(payment Payment) int64 {
	if payment.AmountScale > 0 {
		return payment.AmountScale
	}
	return DefaultAmountScale(payment.Provider)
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
		i18n.Flash(r, "status", "No pending payments to check.")
	case result.Failed > 0:
		i18n.Flash(r, "error", "Updated :updated of :checked pending payments; :failed could not be checked.",
			"updated", formatInt64(int64(result.Updated)), "checked", formatInt64(int64(result.Checked)), "failed", formatInt64(int64(result.Failed)))
	default:
		i18n.Flash(r, "status", "Updated :updated of :checked pending payments.", "updated", formatInt64(int64(result.Updated)), "checked", formatInt64(int64(result.Checked)))
	}
	return web.Redirect(tenancyPath(r, "/payments"))
}

type statementForm struct {
	Provider string `json:"provider"`
	Day      string `json:"day"`
}

func (f *statementForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Provider, rule.Required, rule.Max(64)),
		rule.Field(&f.Day, rule.Required, rule.Max(32)),
	)
}

// StatementShow is GET /payments/statements: pick a channel and day, or show a match.
func StatementShow(r *web.Request) *web.Response {
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))
	day := strings.TrimSpace(r.URL.Query().Get("day"))
	props := inertia.Props{
		"providers": StatementProviders(),
		"provider":  provider,
		"day":       day,
	}
	if provider == "" || day == "" {
		return inertia.Render("admin/payments/Statement", props)
	}
	from, err := parseStatementDay(day)
	if err != nil {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "day", Messages: []string{"Use a date like 2026-12-08."}}}})
	}
	result, err := MatchStatement(r, provider, module.PaymentReconcile{From: from, To: from})
	if err != nil {
		i18n.Flash(r, "error", "Couldn't match the statement: :detail", "detail", err.Error())
		return inertia.Render("admin/payments/Statement", props)
	}
	scale := DefaultAmountScale(provider)
	props["result"] = result
	props["scale"] = scale
	return inertia.Render("admin/payments/Statement", props)
}

// StatementStore redirects to the statement page with provider + day query.
func StatementStore(r *web.Request) *web.Response {
	form, err := r.Validate[statementForm]()
	if err != nil {
		return web.Fail(err)
	}
	if module.PaymentProviderNamed(form.Provider) == nil {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "provider", Messages: []string{"Unknown payment provider."}}}})
	}
	if _, err := parseStatementDay(form.Day); err != nil {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "day", Messages: []string{"Use a date like 2026-12-08."}}}})
	}
	return web.Redirect(tenancyPath(r, "/payments/statements?provider="+form.Provider+"&day="+form.Day))
}

// statementZone is where the channels with a statement (Alipay, WeChat Pay)
// start and end its day.
var statementZone = time.FixedZone("CST", 8*3600)

func parseStatementDay(day string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", day, statementZone)
}
