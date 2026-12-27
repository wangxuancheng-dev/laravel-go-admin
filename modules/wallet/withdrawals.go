package wallet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
	"app/modules/privacy"
)

const (
	WithdrawalPending   = "pending"
	WithdrawalApproved  = "approved"
	WithdrawalRejected  = "rejected"
	WithdrawalCancelled = "cancelled"
)

// WithdrawalRequest is a tenant payout ask reviewed on the platform database.
type WithdrawalRequest struct {
	ID         int64  `json:"id"`
	TenantID   int64  `json:"tenant_id"`
	TenantCode string `json:"tenant_code"`
	Currency   string `json:"currency"`
	Scale      int64  `json:"scale" db:",default"`
	Amount     int64  `json:"amount"`
	Note       string `json:"note" db:",default"`
	// Reference is where the platform should pay (bank, account name, number).
	Reference       crypt.Encrypted[string] `json:"-"`
	ProofMediaID    *int64                  `json:"proof_media_id"`
	PayoutAccountID *int64                  `json:"payout_account_id"`
	BankCode        string                  `json:"bank_code" db:",default"`
	AccountName     string                  `json:"account_name" db:",default"`
	AccountNo       crypt.Encrypted[string] `json:"-"`
	Address         string                  `json:"address" db:",default"`
	Status          string                  `json:"status"`
	PayoutID        *int64                  `json:"payout_id"`
	Requester       string                  `json:"requester" db:",default"`
	ReviewNote      string                  `json:"review_note" db:",default"`
	ReviewedBy      string                  `json:"reviewed_by" db:",default"`
	ReviewedAt      *time.Time              `json:"reviewed_at"`
	CreatedAt       time.Time               `json:"created_at"`
	UpdatedAt       time.Time               `json:"updated_at"`
}

func (WithdrawalRequest) TableName() string { return "wallet_withdrawal_requests" }

// MarshalJSON shows the receiving account to the pages allowed to list requests.
func (w WithdrawalRequest) MarshalJSON() ([]byte, error) {
	type row WithdrawalRequest
	return json.Marshal(struct {
		row
		Reference string `json:"reference"`
		AccountNo string `json:"account_no"`
	}{row(w), w.Reference.Value, w.AccountNo.Value})
}

// mask hides the receiving bank account's number. A coin address is public,
// and whoever asked has to be able to check it.
func (w *WithdrawalRequest) mask() {
	if IsCryptoCurrency(w.Currency) {
		return
	}
	number := w.AccountNo.Value
	w.AccountNo.Value = privacy.Account(number)
	if number != "" {
		w.Reference.Value = strings.ReplaceAll(w.Reference.Value, number, w.AccountNo.Value)
		return
	}
	w.Reference.Value = privacy.Text(w.Reference.Value)
}

// WithdrawalInput creates a pending withdrawal against an existing balance.
type WithdrawalInput struct {
	Currency        string
	Scale           int64
	Amount          int64 // whole currency units
	Note            string
	Reference       string
	ProofMediaID    *int64
	PayoutAccountID *int64
	Address         string
	Requester       string
}

// RequestWithdrawal stores a pending request after checking the tenant balance.
func RequestWithdrawal(ctx context.Context, in WithdrawalInput) (WithdrawalRequest, error) {
	tenant := tenancy.From(ctx).Tenant
	if tenant == nil {
		return WithdrawalRequest{}, fmt.Errorf("wallet: withdrawal requires a tenant")
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		return WithdrawalRequest{}, inputError("currency", "Choose a currency.")
	}
	scale := in.Scale
	if scale < 1 {
		scale = 1
	}
	if err := AssertRequestAmount(ctx, "withdrawal", currency, scale, in.Amount); err != nil {
		return WithdrawalRequest{}, err
	}
	if err := ensureBalance(ctx, currency, scale, payments.ScaleAmount(in.Amount, scale)); err != nil {
		return WithdrawalRequest{}, err
	}
	now := date.Now(ctx)
	row := WithdrawalRequest{
		TenantID: tenant.ID, TenantCode: tenant.Code,
		Currency: currency, Scale: scale, Amount: in.Amount,
		Note: strings.TrimSpace(in.Note), Reference: crypt.NewEncrypted(strings.TrimSpace(in.Reference)),
		ProofMediaID: in.ProofMediaID,
		Status:       WithdrawalPending, Requester: strings.TrimSpace(in.Requester),
		CreatedAt: now, UpdatedAt: now,
	}
	switch {
	case IsCryptoCurrency(currency):
		row.Address = strings.TrimSpace(in.Address)
		if row.Address == "" {
			return WithdrawalRequest{}, inputError("address", "Enter the withdrawal address.")
		}
		if in.PayoutAccountID != nil {
			return WithdrawalRequest{}, inputError("payout_account_id", "Choose a bank account currency.")
		}
		row.Reference.Value = row.Address
	case in.PayoutAccountID != nil:
		account, err := model.Find[PayoutAccount](ctx, *in.PayoutAccountID)
		if db.IsNotFound(err) || err == nil && account.Currency != currency {
			return WithdrawalRequest{}, inputError("payout_account_id", "Choose an account for this currency.")
		}
		if err != nil {
			return WithdrawalRequest{}, err
		}
		row.PayoutAccountID, row.BankCode = &account.ID, account.BankCode
		row.AccountName, row.AccountNo = account.AccountName, account.AccountNo
		row.Reference.Value = strings.Join([]string{account.BankName, account.AccountName, account.AccountNo.Value}, " · ")
	case row.Reference.Value == "":
		return WithdrawalRequest{}, inputError("reference", "Enter the receiving account.")
	}
	if err := createWithProof(ctx, &row, &row.ID, withdrawalProofType, in.ProofMediaID); err != nil {
		return WithdrawalRequest{}, err
	}
	return row, nil
}

// CancelWithdrawal lets the tenant drop its own pending request.
func CancelWithdrawal(ctx context.Context, id int64) error {
	tenant := tenancy.From(ctx).Tenant
	if tenant == nil {
		return fmt.Errorf("wallet: withdrawal requires a tenant")
	}
	row, err := model.Query[WithdrawalRequest]().Where("tenant_id", "=", tenant.ID).Find(tenancy.Platform(ctx), id)
	if db.IsNotFound(err) {
		return i18n.NewError("This withdrawal request has already been handled.")
	}
	if err != nil {
		return err
	}
	return closeWithdrawal(ctx, ctx, row, "", db.Values{
		"status": WithdrawalCancelled, "updated_at": date.Now(ctx),
	})
}

// closeWithdrawal ends a pending request without paying it. An approval cut
// short after its debit leaves the request pending with the money held, so the
// hold is released too; if that fails the request stays pending to try again.
// tenantCtx is nil when the tenant, and so its wallet, no longer exists.
func closeWithdrawal(ctx, tenantCtx context.Context, row WithdrawalRequest, actor string, values db.Values) error {
	return db.Transaction(tenancy.Platform(ctx), func(tx context.Context) error {
		n, err := db.Table("wallet_withdrawal_requests").
			WhereEq("id", row.ID).
			WhereEq("status", WithdrawalPending).
			Update(tx, values)
		if err != nil {
			return err
		}
		if n == 0 {
			return i18n.NewError("This withdrawal request has already been handled.")
		}
		if tenantCtx == nil {
			return nil
		}
		return releaseWithdrawalHoldIfPosted(tenantCtx, row, actor)
	})
}

// ApproveWithdrawal debits the tenant wallet once and marks the request approved.
// When payoutProductID is set for a bank withdrawal, a channel payout is created
// first; if the provider refuses it the request stays pending and nothing is
// debited, and if its answer is unknown the hold stays until the payout settles.
// Crypto withdrawals ignore payoutProductID and stay ledger-only.
func ApproveWithdrawal(ctx context.Context, id int64, reviewer, reviewNote string, payoutProductID *int64) error {
	platform := tenancy.Platform(ctx)
	row, err := model.Find[WithdrawalRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != WithdrawalPending {
		return i18n.NewError("This withdrawal request has already been handled.")
	}
	tenant, err := model.Find[models.Tenant](platform, row.TenantID)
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
	reason := strings.TrimSpace(reviewNote)
	if reason == "" {
		reason = "Withdrawal approved"
	}
	key, err := withdrawalHoldKey(tenantCtx, row.ID)
	if err != nil {
		return err
	}
	// Reserve funds before approve/CAS so concurrent approvals cannot all
	// pass a stale balance check and overdraw after channel payouts succeed.
	posted, err := Adjust(tenantCtx, AdjustInput{
		Kind: KindDebit, Currency: row.Currency, Scale: row.Scale, Amount: row.Amount,
		Reason: reason, Actor: reviewer,
		Key: key, Ref: withdrawalRef(row.ID),
	})
	if err != nil {
		return err
	}

	now := date.Now(ctx)
	values := db.Values{
		"status": WithdrawalApproved, "review_note": strings.TrimSpace(reviewNote),
		"reviewed_by": strings.TrimSpace(reviewer), "reviewed_at": now, "updated_at": now,
	}
	n, err := db.Table("wallet_withdrawal_requests").
		WhereEq("id", row.ID).
		WhereEq("status", WithdrawalPending).
		Update(platform, values)
	if err != nil {
		return err
	}
	if n == 0 {
		reviewErr := i18n.NewError("This withdrawal request has already been handled.")
		if !posted {
			return reviewErr
		}
		// A concurrent approval that won relies on this hold: keep it then.
		current, err := model.Find[WithdrawalRequest](platform, row.ID)
		if err == nil && current.Status != WithdrawalApproved {
			err = releaseWithdrawalHold(tenantCtx, row, key, reviewer)
		}
		return errors.Join(reviewErr, err)
	}

	if payoutProductID != nil && !IsCryptoCurrency(row.Currency) {
		if err := dispatchChannelWithdrawal(platform, tenantCtx, row, reviewer, *payoutProductID); err != nil {
			return err
		}
	}
	return nil
}

func withdrawalRef(id int64) string { return fmt.Sprintf("withdrawal:%d", id) }

// withdrawalHoldKey is the key of the request's current hold. Each release
// starts a new attempt, so approving again after a failed payout debits again.
func withdrawalHoldKey(tenantCtx context.Context, id int64) (string, error) {
	ref := withdrawalRef(id)
	released, err := db.Table("wallet_entries").WhereEq("ref", ref).WhereEq("kind", KindCredit).Count(tenantCtx)
	if err != nil || released == 0 {
		return ref, err
	}
	return fmt.Sprintf("%s:%d", ref, released+1), nil
}

func releaseWithdrawalHold(tenantCtx context.Context, row WithdrawalRequest, key, actor string) error {
	_, err := Adjust(tenantCtx, AdjustInput{
		Kind: KindCredit, Currency: row.Currency, Scale: row.Scale, Amount: row.Amount,
		Reason: "Withdrawal hold released", Actor: actor,
		Key: key + ":release", Ref: withdrawalRef(row.ID),
	})
	return err
}

func reopenApprovedWithdrawal(ctx context.Context, row WithdrawalRequest) error {
	_, err := db.Table("wallet_withdrawal_requests").
		WhereEq("id", row.ID).
		WhereEq("status", WithdrawalApproved).
		Update(ctx, db.Values{
			"status": WithdrawalPending, "payout_id": nil,
			"review_note": "", "reviewed_by": "", "reviewed_at": nil,
			"updated_at": date.Now(ctx),
		})
	return err
}

func dispatchChannelWithdrawal(platform, tenantCtx context.Context, row WithdrawalRequest, reviewer string, productID int64) error {
	payout, err := createWithdrawalPayout(platform, row, productID)
	if payout.Status == payments.PayoutFailed {
		// Failing the payout already released the hold and reopened the
		// request; this finishes the job if that was cut short.
		return errors.Join(err, reopenFailedWithdrawal(platform, payout))
	}
	if err != nil {
		// Release first: once reopened, a new approval would reuse this hold.
		releaseErr := releaseWithdrawalHoldIfPosted(tenantCtx, row, reviewer)
		reopenErr := reopenApprovedWithdrawal(platform, row)
		return errors.Join(err, releaseErr, reopenErr)
	}
	switch payout.Status {
	case payments.PayoutSucceed:
		return debitWithdrawalPayout(platform, payout)
	default:
		return nil
	}
}

func createWithdrawalPayout(ctx context.Context, row WithdrawalRequest, productID int64) (payments.Payout, error) {
	product, err := model.Find[payments.Product](ctx, productID)
	if err != nil {
		return payments.Payout{}, err
	}
	if product.Status != payments.ProductActive || product.Direction != payments.DirectionPayout {
		return payments.Payout{}, i18n.NewError("Choose an active payout product.")
	}
	if !strings.EqualFold(product.Currency, row.Currency) {
		return payments.Payout{}, i18n.NewError("The payout product's currency must match the withdrawal.")
	}
	if strings.TrimSpace(row.AccountNo.Value) == "" || strings.TrimSpace(row.AccountName) == "" {
		return payments.Payout{}, i18n.NewError("A channel payout needs the receiving account name and number.")
	}
	banks, err := payments.BankParams(product, row.BankCode)
	if err != nil {
		return payments.Payout{}, err
	}
	params := map[string]string{
		"account_no":   strings.TrimSpace(row.AccountNo.Value),
		"account_name": strings.TrimSpace(row.AccountName),
	}
	maps.Copy(params, banks)
	idempotencyKey := withdrawalRef(row.ID)
	latest, err := model.Query[payments.Payout]().
		Where("source", "=", "wallet_withdrawal").
		Where("source_id", "=", fmt.Sprintf("%d", row.ID)).
		OrderByDesc("id").
		First(ctx)
	if err == nil && latest.Status == payments.PayoutFailed {
		idempotencyKey = fmt.Sprintf("%s:retry:%d", idempotencyKey, latest.ID)
	} else if err != nil && !db.IsNotFound(err) {
		return payments.Payout{}, err
	}
	payout, _, err := payments.PayoutWithProduct(ctx, productID, payments.PayoutInput{
		Source:         "wallet_withdrawal",
		SourceID:       fmt.Sprintf("%d", row.ID),
		Amount:         row.Amount,
		Currency:       row.Currency,
		IdempotencyKey: idempotencyKey,
		Params:         params,
		Metadata: map[string]string{
			"tenant_id":   fmt.Sprintf("%d", row.TenantID),
			"tenant_code": row.TenantCode,
		},
		AfterInsert: func(ctx context.Context, payout payments.Payout) error {
			n, err := db.Table("wallet_withdrawal_requests").
				WhereEq("id", row.ID).
				WhereEq("status", WithdrawalApproved).
				WhereNull("payout_id").
				Update(ctx, db.Values{"payout_id": payout.ID, "updated_at": date.Now(ctx)})
			if err != nil {
				return err
			}
			if n != 1 {
				return fmt.Errorf("wallet: withdrawal payout could not be attached")
			}
			return nil
		},
	})
	return payout, err
}

// RejectWithdrawal marks a pending request rejected; nothing is paid.
func RejectWithdrawal(ctx context.Context, id int64, reviewer, reviewNote string) error {
	platform := tenancy.Platform(ctx)
	row, err := model.Find[WithdrawalRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != WithdrawalPending {
		return i18n.NewError("This withdrawal request has already been handled.")
	}
	var tenantCtx context.Context
	tenant, err := model.Find[models.Tenant](platform, row.TenantID)
	if err == nil {
		tenantCtx, err = tenancy.Enter(ctx, tenant)
	}
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	now := date.Now(ctx)
	return closeWithdrawal(ctx, tenantCtx, row, reviewer, db.Values{
		"status": WithdrawalRejected, "review_note": strings.TrimSpace(reviewNote),
		"reviewed_by": strings.TrimSpace(reviewer), "reviewed_at": now, "updated_at": now,
	})
}

func ensureBalance(ctx context.Context, currency string, scale, minor int64) error {
	account, err := model.Query[Account]().
		Where("currency", "=", currency).
		Where("scale", "=", scale).
		First(ctx)
	if err != nil || account.Balance < minor {
		return ErrInsufficientBalance
	}
	return nil
}

func createWithdrawalRequestsTable(ctx context.Context) error {
	return schema.Create(ctx, "wallet_withdrawal_requests", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("tenant_id")
		table.String("tenant_code")
		table.String("currency")
		table.BigInteger("scale").Default(1)
		table.BigInteger("amount")
		table.String("note").Length(500).Default("")
		table.Text("reference") // encrypted
		table.BigInteger("proof_media_id").Nullable()
		table.BigInteger("payout_account_id").Nullable()
		table.String("bank_code").Default("")
		table.String("account_name").Default("")
		table.Text("account_no") // encrypted
		table.String("address").Default("")
		table.String("status")
		table.ForeignID("payout_id").Nullable().Constrained().RestrictOnDelete()
		table.String("requester").Default("")
		table.String("review_note").Length(500).Default("")
		table.String("reviewed_by").Default("")
		table.Timestamp("reviewed_at").Nullable()
		table.Timestamps()

		table.Index("status", "id")
		table.Index("tenant_id", "status")
		table.Index("payout_id")
	})
}
