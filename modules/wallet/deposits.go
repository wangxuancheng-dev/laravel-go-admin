package wallet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/internal/i18n"
	"app/internal/schemautil"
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
	// CreditDue is set by the approval and cleared once the wallet is credited.
	CreditDue bool      `json:"-" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
	txHash, err := transactionHash(currency, in.TxHash)
	if err != nil {
		return DepositRequest{}, err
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
	err = createWithProof(ctx, &row, &row.ID, depositProofType, in.ProofMediaID)
	if db.IsUniqueViolation(err) {
		return DepositRequest{}, inputError("tx_hash", "A deposit request with this transaction hash already exists.")
	}
	if err != nil {
		return DepositRequest{}, err
	}
	return row, nil
}

var hexHash = regexp.MustCompile(`^(0x)?[0-9a-f]{64}$`)

// transactionHash writes a transfer's hash the one way its network does, so
// the unique index sees the same transfer however it was typed.
func transactionHash(currency, raw string) (string, error) {
	hash := strings.TrimSpace(raw)
	if !IsCryptoCurrency(currency) {
		return hash, nil
	}
	if hash == "" {
		return "", inputError("tx_hash", "Enter the transaction hash.")
	}
	prefix := ""
	switch {
	case strings.HasSuffix(currency, "-ERC20"):
		prefix = "0x"
	case !strings.HasSuffix(currency, "-TRC20"):
		return hash, nil
	}
	hash = strings.ToLower(hash)
	if !hexHash.MatchString(hash) {
		return "", inputError("tx_hash", "Enter the transaction hash as 64 hexadecimal characters.")
	}
	return prefix + strings.TrimPrefix(hash, "0x"), nil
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
		return i18n.NewError("This deposit request has already been handled.")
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
		return i18n.NewError("This deposit request has already been handled.")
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
	now := date.Now(ctx)
	n, err := db.Table("wallet_deposit_requests").
		WhereEq("id", row.ID).
		WhereEq("status", DepositPending).
		Update(platform, db.Values{
			"status": DepositApproved, "review_note": strings.TrimSpace(reviewNote),
			"reviewed_by": strings.TrimSpace(reviewer), "reviewed_at": now, "updated_at": now,
			"credit_due": true,
		})
	if err != nil {
		return err
	}
	if n == 0 {
		return i18n.NewError("This deposit request has already been handled.")
	}

	row.ReviewNote, row.ReviewedBy = strings.TrimSpace(reviewNote), reviewer
	if err := creditDeposit(platform, tenantCtx, row); err != nil {
		// Claim won but credit failed: return to pending so ops can retry.
		_, reopenErr := db.Table("wallet_deposit_requests").
			WhereEq("id", row.ID).
			WhereEq("status", DepositApproved).
			WhereEq("credit_due", true).
			Update(platform, db.Values{
				"status": DepositPending, "review_note": "", "reviewed_by": "",
				"reviewed_at": nil, "credit_due": false, "updated_at": date.Now(ctx),
			})
		return errors.Join(err, reopenErr)
	}
	return nil
}

// creditDeposit credits an approved deposit once.
func creditDeposit(platform, tenantCtx context.Context, row DepositRequest) error {
	reason := row.ReviewNote
	if reason == "" {
		reason = "Deposit approved"
	}
	if row.Reference != "" {
		reason = reason + " · " + row.Reference
	}
	if _, err := Adjust(tenantCtx, AdjustInput{
		Kind: KindCredit, Currency: row.Currency, Scale: row.Scale, Amount: row.Amount,
		Reason: reason, Actor: row.ReviewedBy,
		Key: fmt.Sprintf("deposit:%d", row.ID),
		Ref: fmt.Sprintf("deposit:%d", row.ID),
	}); err != nil {
		return err
	}
	// The credit is posted: an error here must not reopen the request, and the
	// next CreditApprovedDeposits clears the mark.
	if _, err := db.Table("wallet_deposit_requests").WhereEq("id", row.ID).
		Update(platform, db.Values{"credit_due": false}); err != nil {
		slog.WarnContext(platform, "Deposit credited but still marked as due.", "deposit", row.ID, "error", err)
	}
	return nil
}

// CreditApprovedDeposits credits deposits whose approval was cut short before
// the wallet was credited, ten minutes on.
func CreditApprovedDeposits(ctx context.Context) error {
	platform := tenancy.Platform(ctx)
	if !tenancy.Enabled(ctx) {
		return nil // requests come from tenants
	}
	rows, err := model.Query[DepositRequest]().
		Where("status", "=", DepositApproved).Where("credit_due", "=", true).
		Where("updated_at", "<=", date.Now(ctx).Add(-10*time.Minute)).
		OrderBy("id").Get(platform)
	if err != nil {
		return err
	}
	var errs []error
	for _, row := range rows {
		tenantCtx, err := enterTenant(ctx, row.TenantID)
		if err == nil {
			err = creditDeposit(platform, tenantCtx, row)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("deposit %d: %w", row.ID, err))
		}
	}
	return errors.Join(errs...)
}

// RejectDeposit marks a pending request rejected without touching the ledger.
func RejectDeposit(ctx context.Context, id int64, reviewer, reviewNote string) error {
	platform := tenancy.Platform(ctx)
	row, err := model.Find[DepositRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != DepositPending {
		return i18n.NewError("This deposit request has already been handled.")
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
		return i18n.NewError("This deposit request has already been handled.")
	}
	return nil
}

func createDepositRequestsTable(ctx context.Context) error {
	err := schema.Create(ctx, "wallet_deposit_requests", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("tenant_id")
		table.String("tenant_code")
		table.String("currency")
		table.BigInteger("scale").Default(1)
		table.BigInteger("amount")
		table.String("note").Length(500).Default("")
		table.String("reference").Default("")
		table.BigInteger("proof_media_id").Nullable()
		table.String("tx_hash").Default("")
		table.String("status")
		table.String("requester").Default("")
		table.String("review_note").Length(500).Default("")
		table.String("reviewed_by").Default("")
		table.Timestamp("reviewed_at").Nullable()
		table.Boolean("credit_due").Default(false)
		table.Timestamps()

		table.Index("status", "id")
		table.Index("tenant_id", "status")
	})
	if err != nil {
		return err
	}
	// One transfer can't be credited twice; a rejected or cancelled request
	// frees its hash to be sent again.
	return schemautil.UniqueWhere(ctx, "wallet_deposit_requests_tx_hash_unique", "wallet_deposit_requests",
		"status in ('pending', 'approved') and tx_hash <> ''", "currency", "tx_hash")
}
