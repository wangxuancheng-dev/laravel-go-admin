package wallet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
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
	Reference       string     `json:"reference" db:",default"`
	ProofMediaID    *int64     `json:"proof_media_id"`
	PayoutAccountID *int64     `json:"payout_account_id"`
	BankCode        string     `json:"bank_code" db:",default"`
	AccountName     string     `json:"account_name" db:",default"`
	AccountNo       string     `json:"account_no" db:",default"`
	Address         string     `json:"address" db:",default"`
	Status          string     `json:"status"`
	PayoutID        *int64     `json:"payout_id"`
	Requester       string     `json:"requester" db:",default"`
	ReviewNote      string     `json:"review_note" db:",default"`
	ReviewedBy      string     `json:"reviewed_by" db:",default"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (WithdrawalRequest) TableName() string { return "wallet_withdrawal_requests" }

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
		Note: strings.TrimSpace(in.Note), Reference: strings.TrimSpace(in.Reference),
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
		row.Reference = row.Address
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
		row.Reference = strings.Join([]string{account.BankName, account.AccountName, account.AccountNo}, " · ")
	case row.Reference == "":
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
	platform := tenancy.Platform(ctx)
	n, err := db.Table("wallet_withdrawal_requests").
		WhereEq("id", id).
		WhereEq("tenant_id", tenant.ID).
		WhereEq("status", WithdrawalPending).
		Update(platform, db.Values{
			"status": WithdrawalCancelled, "updated_at": date.Now(ctx),
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("wallet: only pending withdrawals can be cancelled")
	}
	return nil
}

// ApproveWithdrawal debits the tenant wallet once and marks the request approved.
// When payoutProductID is set for a bank withdrawal, a channel payout is created
// first; on provider failure the request stays pending and nothing is debited.
// Crypto withdrawals ignore payoutProductID and stay ledger-only.
func ApproveWithdrawal(ctx context.Context, id int64, reviewer, reviewNote string, payoutProductID *int64) error {
	platform := tenancy.Platform(ctx)
	row, err := model.Find[WithdrawalRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != WithdrawalPending {
		return fmt.Errorf("wallet: only pending withdrawals can be approved")
	}
	tenant, err := model.Find[models.Tenant](platform, row.TenantID)
	if err != nil {
		return err
	}
	if !tenant.IsServing() {
		return fmt.Errorf("wallet: tenant is not ready")
	}
	tenantCtx, err := tenancy.Enter(ctx, tenant)
	if err != nil {
		return err
	}
	minor := payments.ScaleAmount(row.Amount, row.Scale)
	if err := ensureBalance(tenantCtx, row.Currency, row.Scale, minor); err != nil {
		return err
	}

	if payoutProductID != nil && !IsCryptoCurrency(row.Currency) {
		return approveChannelWithdrawal(platform, row, reviewer, reviewNote, *payoutProductID)
	}

	reason := strings.TrimSpace(reviewNote)
	if reason == "" {
		reason = "Withdrawal approved"
	}
	if row.Reference != "" {
		reason = reason + " · " + row.Reference
	}
	posted, err := Adjust(tenantCtx, AdjustInput{
		Kind: KindDebit, Currency: row.Currency, Scale: row.Scale, Amount: row.Amount,
		Reason: reason, Actor: reviewer,
		Key: fmt.Sprintf("withdrawal:%d", row.ID),
		Ref: fmt.Sprintf("withdrawal:%d", row.ID),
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
		reviewErr := fmt.Errorf("wallet: withdrawal already reviewed")
		current, findErr := model.Find[WithdrawalRequest](platform, row.ID)
		if findErr != nil {
			return errors.Join(reviewErr, findErr)
		}
		if posted && current.Status != WithdrawalApproved {
			_, rollbackErr := Adjust(tenantCtx, AdjustInput{
				Kind: KindCredit, Currency: row.Currency, Scale: row.Scale, Amount: row.Amount,
				Reason: "Withdrawal approval rolled back", Actor: reviewer,
				Key: fmt.Sprintf("withdrawal:%d:rollback", row.ID),
				Ref: fmt.Sprintf("withdrawal:%d", row.ID),
			})
			if rollbackErr != nil {
				return errors.Join(reviewErr, fmt.Errorf("wallet: roll back withdrawal debit: %w", rollbackErr))
			}
		}
		return reviewErr
	}
	return nil
}

func approveChannelWithdrawal(ctx context.Context, row WithdrawalRequest, reviewer, reviewNote string, productID int64) error {
	now := date.Now(ctx)
	n, err := db.Table("wallet_withdrawal_requests").
		WhereEq("id", row.ID).
		WhereEq("status", WithdrawalPending).
		Update(ctx, db.Values{
			"status": WithdrawalApproved, "review_note": strings.TrimSpace(reviewNote),
			"reviewed_by": strings.TrimSpace(reviewer), "reviewed_at": now, "updated_at": now,
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("wallet: withdrawal already reviewed")
	}

	payout, err := createWithdrawalPayout(ctx, row, productID)
	if err != nil {
		reopened, reopenErr := db.Table("wallet_withdrawal_requests").
			WhereEq("id", row.ID).
			WhereEq("status", WithdrawalApproved).
			WhereNull("payout_id").
			Update(ctx, db.Values{
				"status": WithdrawalPending, "review_note": "", "reviewed_by": "",
				"reviewed_at": nil, "updated_at": date.Now(ctx),
			})
		if reopenErr != nil {
			return errors.Join(err, fmt.Errorf("wallet: restore failed withdrawal: %w", reopenErr))
		}
		if reopened != 1 {
			return errors.Join(err, fmt.Errorf("wallet: failed withdrawal could not return to pending"))
		}
		return err
	}

	n, err = db.Table("wallet_withdrawal_requests").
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
	payout, err = model.Find[payments.Payout](ctx, payout.ID)
	if err != nil {
		return err
	}
	switch payout.Status {
	case payments.PayoutSucceed:
		return debitWithdrawalPayout(ctx, payout)
	case payments.PayoutFailed:
		return reopenFailedWithdrawal(ctx, payments.PayoutFailedEvent{Payout: payout})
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
		return payments.Payout{}, fmt.Errorf("wallet: choose an active payout product")
	}
	if !strings.EqualFold(product.Currency, row.Currency) {
		return payments.Payout{}, fmt.Errorf("wallet: payout product currency must match the withdrawal")
	}
	if strings.TrimSpace(row.AccountNo) == "" || strings.TrimSpace(row.AccountName) == "" {
		return payments.Payout{}, fmt.Errorf("wallet: channel payout needs a receiving account name and number")
	}
	banks, err := payments.BankParams(product, row.BankCode)
	if err != nil {
		return payments.Payout{}, err
	}
	params := map[string]string{
		"account_no":   strings.TrimSpace(row.AccountNo),
		"account_name": strings.TrimSpace(row.AccountName),
	}
	for k, v := range banks {
		params[k] = v
	}
	idempotencyKey := fmt.Sprintf("withdrawal:%d", row.ID)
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
	})
	return payout, err
}

// RejectWithdrawal marks a pending request rejected without touching the ledger.
func RejectWithdrawal(ctx context.Context, id int64, reviewer, reviewNote string) error {
	platform := tenancy.Platform(ctx)
	row, err := model.Find[WithdrawalRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != WithdrawalPending {
		return fmt.Errorf("wallet: only pending withdrawals can be rejected")
	}
	now := date.Now(ctx)
	n, err := db.Table("wallet_withdrawal_requests").
		WhereEq("id", row.ID).
		WhereEq("status", WithdrawalPending).
		Update(platform, db.Values{
			"status": WithdrawalRejected, "review_note": strings.TrimSpace(reviewNote),
			"reviewed_by": strings.TrimSpace(reviewer), "reviewed_at": now, "updated_at": now,
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("wallet: withdrawal already reviewed")
	}
	return nil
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
		table.String("note").Default("")
		table.String("reference").Default("")
		table.BigInteger("proof_media_id").Nullable()
		table.BigInteger("payout_account_id").Nullable()
		table.String("bank_code").Default("")
		table.String("account_name").Default("")
		table.String("account_no").Default("")
		table.String("address").Default("")
		table.String("status")
		table.BigInteger("payout_id").Nullable()
		table.String("requester").Default("")
		table.String("review_note").Default("")
		table.String("reviewed_by").Default("")
		table.Timestamp("reviewed_at").Nullable()
		table.Timestamps()

		table.Index("status", "id")
		table.Index("tenant_id", "status")
	})
}
