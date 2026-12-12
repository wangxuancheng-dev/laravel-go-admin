package wallet

import (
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
)

type depositForm struct {
	Currency     string `json:"currency"`
	Scale        int64  `json:"scale"`
	Amount       int64  `json:"amount"`
	Note         string `json:"note"`
	Reference    string `json:"reference"`
	ProofMediaID *int64 `json:"proof_media_id"`
	TxHash       string `json:"tx_hash"`
}

func (f *depositForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Currency, rule.Required, rule.Max(16)),
		rule.Field(&f.Scale, rule.Min(1)),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.Note, rule.Max(500)),
		rule.Field(&f.Reference, rule.Max(120)),
		rule.Field(&f.TxHash, rule.Max(128)),
	)
}

type depositReviewForm struct {
	ReviewNote string `json:"review_note"`
}

func (f *depositReviewForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ReviewNote, rule.Max(500)))
}

type withdrawalReviewForm struct {
	ReviewNote      string `json:"review_note"`
	PayoutProductID *int64 `json:"payout_product_id"`
}

func (f *withdrawalReviewForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ReviewNote, rule.Max(500)))
}

type requestListQuery struct {
	Q      string `json:"q"`
	Status string `json:"status"`
}

func (q *requestListQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(50)),
		rule.Field(&q.Status, rule.In("", DepositPending, DepositApproved, DepositRejected, DepositCancelled)),
	)
}

// DepositStore records a pending top-up request for the current tenant.
func DepositStore(r *web.Request) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	form, err := r.Validate[depositForm]()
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
	if _, err := RequestDeposit(r, DepositInput{
		Currency: form.Currency, Scale: form.Scale, Amount: form.Amount,
		Note: form.Note, Reference: form.Reference, Requester: requester,
		ProofMediaID: form.ProofMediaID, TxHash: form.TxHash,
	}); err != nil {
		return i18n.Fail(r, err)
	}
	i18n.Flash(r, "status", "wallet.deposit_submitted")
	return web.Redirect(tenancy.Path(r, "/wallet"))
}

// DepositDestroy cancels the tenant's own pending request.
func DepositDestroy(r *web.Request) *web.Response {
	if tenancy.From(r).Tenant == nil {
		return web.Abort(404)
	}
	id, err := r.PathInt("deposit")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	if err := CancelDeposit(r, id); err != nil {
		flashFailure(r, err, "wallet.cancel_failed")
		return web.Redirect(tenancy.Path(r, "/wallet"))
	}
	i18n.Flash(r, "status", "wallet.deposit_cancelled")
	return web.Redirect(tenancy.Path(r, "/wallet"))
}

// DepositIndex lists deposit requests across tenants for platform review.
func DepositIndex(r *web.Request) *web.Response {
	q, err := r.Query[requestListQuery]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	query := model.Query[DepositRequest]().OrderByDesc("id")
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
	return inertia.Render("platform/wallet/Deposits", inertia.Props{
		"items":  page.WithQueryString(),
		"q":      strings.TrimSpace(q.Q),
		"status": q.Status,
	})
}

// DepositApproveStore credits the tenant wallet and marks the request approved.
func DepositApproveStore(r *web.Request) *web.Response {
	return reviewDeposit(r, true)
}

// DepositRejectStore marks the request rejected without a ledger change.
func DepositRejectStore(r *web.Request) *web.Response {
	return reviewDeposit(r, false)
}

func reviewDeposit(r *web.Request, approve bool) *web.Response {
	row, err := model.FromRoute[DepositRequest](r, "deposit")
	if err != nil {
		return i18n.Fail(r, err)
	}
	form, err := r.Validate[depositReviewForm]()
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
	path := tenancy.Path(r, "/wallet/deposits")
	var reviewErr error
	if approve {
		reviewErr = ApproveDeposit(r, row.ID, reviewer, form.ReviewNote)
	} else {
		reviewErr = RejectDeposit(r, row.ID, reviewer, form.ReviewNote)
	}
	if reviewErr != nil {
		flashFailure(r, reviewErr, "wallet.review_failed")
		return web.Redirect(path)
	}
	if approve {
		i18n.Flash(r, "status", "wallet.deposit_approved")
	} else {
		i18n.Flash(r, "status", "wallet.deposit_rejected")
	}
	return web.Redirect(path)
}

func depositRowsForTenant(r *web.Request, limit int) ([]DepositRequest, error) {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return nil, nil
	}
	return model.Query[DepositRequest]().
		Where("tenant_id", "=", tenant.ID).
		OrderByDesc("id").
		Limit(limit).
		Get(tenancy.Platform(r))
}
