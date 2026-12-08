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
)

const (
	DepositPending   = "pending"
	DepositApproved  = "approved"
	DepositRejected  = "rejected"
	DepositCancelled = "cancelled"
)

// DepositRequest is a tenant top-up ask reviewed on the platform database.
type DepositRequest struct {
	ID           int64      `json:"id"`
	TenantID     int64      `json:"tenant_id"`
	TenantCode   string     `json:"tenant_code"`
	Currency     string     `json:"currency"`
	Scale        int64      `json:"scale" db:",default"`
	Amount       int64      `json:"amount"`
	Note         string     `json:"note" db:",default"`
	Reference    string     `json:"reference" db:",default"`
	ProofMediaID *int64     `json:"proof_media_id"`
	TxHash       string     `json:"tx_hash" db:",default"`
	Status       string     `json:"status"`
	Requester    string     `json:"requester" db:",default"`
	ReviewNote   string     `json:"review_note" db:",default"`
	ReviewedBy   string     `json:"reviewed_by" db:",default"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (DepositRequest) TableName() string { return "wallet_deposit_requests" }

// DepositInput creates a pending deposit request on the platform database.
type DepositInput struct {
	Currency     string
	Scale        int64
	Amount       int64 // whole currency units
	Note         string
	Reference    string
	ProofMediaID *int64
	TxHash       string
	Requester    string
}

// RequestDeposit stores a pending request for the current tenant.
func RequestDeposit(ctx context.Context, in DepositInput) (DepositRequest, error) {
	tenant := tenancy.From(ctx).Tenant
	if tenant == nil {
		return DepositRequest{}, fmt.Errorf("wallet: deposit requires a tenant")
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		return DepositRequest{}, inputError("currency", "Choose a currency.")
	}
	scale := in.Scale
	if scale < 1 {
		scale = 1
	}
	if err := AssertRequestAmount(ctx, "deposit", currency, scale, in.Amount); err != nil {
		return DepositRequest{}, err
	}
	txHash := strings.TrimSpace(in.TxHash)
	if IsCryptoCurrency(currency) && txHash == "" {
		return DepositRequest{}, inputError("tx_hash", "Enter the transaction hash.")
	}
	now := date.Now(ctx)
	row := DepositRequest{
		TenantID: tenant.ID, TenantCode: tenant.Code,
		Currency: currency, Scale: scale, Amount: in.Amount,
		Note: strings.TrimSpace(in.Note), Reference: strings.TrimSpace(in.Reference),
		ProofMediaID: in.ProofMediaID, TxHash: txHash,
		Status: DepositPending, Requester: strings.TrimSpace(in.Requester),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := createWithProof(ctx, &row, &row.ID, depositProofType, in.ProofMediaID); err != nil {
		return DepositRequest{}, err
	}
	return row, nil
}

// CancelDeposit lets the tenant drop its own pending request.
func CancelDeposit(ctx context.Context, id int64) error {
	tenant := tenancy.From(ctx).Tenant
	if tenant == nil {
		return fmt.Errorf("wallet: deposit requires a tenant")
	}
	platform := tenancy.Platform(ctx)
	n, err := db.Table("wallet_deposit_requests").
		WhereEq("id", id).
		WhereEq("tenant_id", tenant.ID).
		WhereEq("status", DepositPending).
		Update(platform, db.Values{
			"status": DepositCancelled, "updated_at": date.Now(ctx),
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("wallet: only pending deposits can be cancelled")
	}
	return nil
}

// ApproveDeposit credits the tenant wallet once and marks the request approved.
func ApproveDeposit(ctx context.Context, id int64, reviewer, reviewNote string) error {
	platform := tenancy.Platform(ctx)
	row, err := model.Find[DepositRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != DepositPending {
		return fmt.Errorf("wallet: only pending deposits can be approved")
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
	reason := strings.TrimSpace(reviewNote)
	if reason == "" {
		reason = "Deposit approved"
	}
	if row.Reference != "" {
		reason = reason + " · " + row.Reference
	}
	posted, err := Adjust(tenantCtx, AdjustInput{
		Kind: KindCredit, Currency: row.Currency, Scale: row.Scale, Amount: row.Amount,
		Reason: reason, Actor: reviewer,
		Key: fmt.Sprintf("deposit:%d", row.ID),
		Ref: fmt.Sprintf("deposit:%d", row.ID),
	})
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	n, err := db.Table("wallet_deposit_requests").
		WhereEq("id", row.ID).
		WhereEq("status", DepositPending).
		Update(platform, db.Values{
			"status": DepositApproved, "review_note": strings.TrimSpace(reviewNote),
			"reviewed_by": strings.TrimSpace(reviewer), "reviewed_at": now, "updated_at": now,
		})
	if err != nil {
		return err
	}
	if n == 0 {
		reviewErr := fmt.Errorf("wallet: deposit already reviewed")
		current, findErr := model.Find[DepositRequest](platform, row.ID)
		if findErr != nil {
			return errors.Join(reviewErr, findErr)
		}
		if posted && current.Status != DepositApproved {
			_, rollbackErr := Adjust(tenantCtx, AdjustInput{
				Kind: KindDebit, Currency: row.Currency, Scale: row.Scale, Amount: row.Amount,
				Reason: "Deposit approval rolled back", Actor: reviewer,
				Key: fmt.Sprintf("deposit:%d:rollback", row.ID),
				Ref: fmt.Sprintf("deposit:%d", row.ID),
			})
			if rollbackErr != nil {
				return errors.Join(reviewErr, fmt.Errorf("wallet: roll back deposit credit: %w", rollbackErr))
			}
		}
		return reviewErr
	}
	return nil
}

// RejectDeposit marks a pending request rejected without touching the ledger.
func RejectDeposit(ctx context.Context, id int64, reviewer, reviewNote string) error {
	platform := tenancy.Platform(ctx)
	row, err := model.Find[DepositRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != DepositPending {
		return fmt.Errorf("wallet: only pending deposits can be rejected")
	}
	now := date.Now(ctx)
	n, err := db.Table("wallet_deposit_requests").
		WhereEq("id", row.ID).
		WhereEq("status", DepositPending).
		Update(platform, db.Values{
			"status": DepositRejected, "review_note": strings.TrimSpace(reviewNote),
			"reviewed_by": strings.TrimSpace(reviewer), "reviewed_at": now, "updated_at": now,
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("wallet: deposit already reviewed")
	}
	return nil
}

func createDepositRequestsTable(ctx context.Context) error {
	return schema.Create(ctx, "wallet_deposit_requests", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("tenant_id")
		table.String("tenant_code")
		table.String("currency")
		table.BigInteger("scale").Default(1)
		table.BigInteger("amount")
		table.String("note").Default("")
		table.String("reference").Default("")
		table.BigInteger("proof_media_id").Nullable()
		table.String("tx_hash").Default("")
		table.String("status")
		table.String("requester").Default("")
		table.String("review_note").Default("")
		table.String("reviewed_by").Default("")
		table.Timestamp("reviewed_at").Nullable()
		table.Timestamps()

		table.Index("status", "id")
		table.Index("tenant_id", "status")
	})
}
