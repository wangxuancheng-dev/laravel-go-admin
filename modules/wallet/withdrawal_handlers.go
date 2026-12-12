package wallet

import (
	"errors"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/modules/payments"
)

type withdrawalForm struct {
	Currency        string `json:"currency"`
	Scale           int64  `json:"scale"`
	Amount          int64  `json:"amount"`
	Note            string `json:"note"`
	Reference       string `json:"reference"`
	PayoutAccountID *int64 `json:"payout_account_id"`
	ProofMediaID    *int64 `json:"proof_media_id"`
	Address         string `json:"address"`
}

func (f *withdrawalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Currency, rule.Required, rule.Max(16)),
		rule.Field(&f.Scale, rule.Min(1)),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.Reference, rule.Max(255)),
		rule.Field(&f.Address, rule.Max(255)),
		rule.Field(&f.Note, rule.Max(500)),
	)
}

// WithdrawalStore records a pending withdrawal against an existing balance.
func WithdrawalStore(r *web.Request) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	form, err := r.Validate[withdrawalForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	if form.ProofMediaID != nil && !authz.Can(r, "media.view") && !authz.Can(r, "media.manage") {
		return web.Abort(403)
	}
	requester := ""
	if user := authz.User(r); user != nil {
		requester = strings.TrimSpace(user.Email)
		if requester == "" {
			requester = strings.TrimSpace(user.Name)
		}
	}
	if _, err := RequestWithdrawal(r, WithdrawalInput{
		Currency: form.Currency, Scale: form.Scale, Amount: form.Amount,
		Note: form.Note, Reference: form.Reference, Requester: requester,
		PayoutAccountID: form.PayoutAccountID, ProofMediaID: form.ProofMediaID, Address: form.Address,
	}); err != nil {
		if errors.Is(err, ErrInsufficientBalance) {
			return i18n.Fail(r, &web.InputError{Fields: validation.Errors{
				{Field: "amount", Messages: []string{i18n.Msg("wallet.insufficient_balance")}},
			}})
		}
		return i18n.Fail(r, err)
	}
	i18n.Flash(r, "status", "wallet.withdrawal_submitted")
	return web.Redirect(tenancy.Path(r, "/wallet"))
}

// WithdrawalDestroy cancels the tenant's own pending request.
func WithdrawalDestroy(r *web.Request) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	id, err := r.PathInt("withdrawal")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	if err := CancelWithdrawal(r, id); err != nil {
		flashFailure(r, err, "wallet.cancel_failed")
		return web.Redirect(tenancy.Path(r, "/wallet"))
	}
	i18n.Flash(r, "status", "wallet.withdrawal_cancelled")
	return web.Redirect(tenancy.Path(r, "/wallet"))
}

// WithdrawalIndex lists withdrawal requests across tenants for platform review.
func WithdrawalIndex(r *web.Request) *web.Response {
	q, err := r.Query[requestListQuery]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	query := model.Query[WithdrawalRequest]().OrderByDesc("id")
	if code := strings.TrimSpace(q.Q); code != "" {
		query = query.WhereLike("tenant_code", queryutil.EscapeLike(code)+"%", false)
	}
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	page, err := query.Paginate(r, queryutil.Page(r, 20))
	if err != nil {
		return i18n.Fail(r, err)
	}
	products, err := model.Query[payments.Product]().
		Where("status", "=", payments.ProductActive).
		Where("direction", "=", payments.DirectionPayout).
		OrderBy("currency").
		OrderBy("id").
		Get(r)
	if err != nil {
		return i18n.Fail(r, err)
	}
	return inertia.Render("platform/wallet/Withdrawals", inertia.Props{
		"items":           page.WithQueryString(),
		"q":               strings.TrimSpace(q.Q),
		"status":          q.Status,
		"payout_products": products,
	})
}

// WithdrawalApproveStore debits the tenant wallet and marks the request approved.
func WithdrawalApproveStore(r *web.Request) *web.Response {
	return reviewWithdrawal(r, true)
}

// WithdrawalRejectStore marks the request rejected without a ledger change.
func WithdrawalRejectStore(r *web.Request) *web.Response {
	return reviewWithdrawal(r, false)
}

func reviewWithdrawal(r *web.Request, approve bool) *web.Response {
	row, err := model.FromRoute[WithdrawalRequest](r, "withdrawal")
	if err != nil {
		return i18n.Fail(r, err)
	}
	form, err := r.Validate[withdrawalReviewForm]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	reviewer := ""
	if user := authz.User(r); user != nil {
		reviewer = strings.TrimSpace(user.Email)
		if reviewer == "" {
			reviewer = strings.TrimSpace(user.Name)
		}
	}
	path := tenancy.Path(r, "/wallet/withdrawals")
	var reviewErr error
	if approve {
		reviewErr = ApproveWithdrawal(r, row.ID, reviewer, form.ReviewNote, form.PayoutProductID)
	} else {
		reviewErr = RejectWithdrawal(r, row.ID, reviewer, form.ReviewNote)
	}
	if reviewErr != nil {
		flashFailure(r, reviewErr, "wallet.review_failed")
		return web.Redirect(path)
	}
	if approve {
		i18n.Flash(r, "status", "wallet.withdrawal_approved")
	} else {
		i18n.Flash(r, "status", "wallet.withdrawal_rejected")
	}
	return web.Redirect(path)
}

func withdrawalRowsForTenant(r *web.Request, limit int) ([]WithdrawalRequest, error) {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return nil, nil
	}
	return model.Query[WithdrawalRequest]().
		Where("tenant_id", "=", tenant.ID).
		OrderByDesc("id").
		Limit(limit).
		Get(tenancy.Platform(r))
}
