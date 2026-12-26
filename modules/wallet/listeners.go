package wallet

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
)

func init() {
	// Settlement hooks fail the channel notify when ledger work fails so the
	// provider retries. Event listeners keep in-process Publish paths working
	// (tests, admin tools); posting keys make the double path idempotent.
	payments.OnPaid(func(ctx context.Context, p payments.Payment) error {
		return creditPaid(ctx, p)
	})
	payments.OnPayoutSucceed(func(ctx context.Context, p payments.Payout) error {
		return settlePayoutSucceed(ctx, p)
	})
	payments.OnPayoutFailed(func(ctx context.Context, p payments.Payout) error {
		return settlePayoutFailed(ctx, p)
	})
	payments.OnRefunded(func(ctx context.Context, payment payments.Payment, refund payments.Refund) error {
		return debitRefund(ctx, payments.Refunded{Payment: payment, Refund: refund})
	})
}

// listeners keep events.Publish callers working alongside OnPaid/OnPayout hooks.
var listeners = []laravel.Listener{
	laravel.Listen(func(ctx context.Context, e payments.Paid) error {
		return creditPaid(ctx, e.Payment)
	}),
	laravel.Listen(func(ctx context.Context, e payments.PayoutSucceedEvent) error {
		return settlePayoutSucceed(ctx, e.Payout)
	}),
	laravel.Listen(func(ctx context.Context, e payments.PayoutFailedEvent) error {
		return settlePayoutFailed(ctx, e.Payout)
	}),
	laravel.Listen(debitRefund),
}

// debitRefund takes refunded money back out once the channel confirms the
// refund. Pending and rejected refunds leave the ledger alone. Payments that
// never credited the wallet (see creditPaid) skip.
func debitRefund(ctx context.Context, e payments.Refunded) error {
	r := e.Refund
	if r.Status != payments.RefundSucceeded {
		return nil
	}
	if e.Payment.Source == "billing" {
		return nil
	}
	ref := fmt.Sprintf("payment:%d", e.Payment.ID)
	credited, err := db.Table("wallet_entries").WhereEq("key", ref+":paid").Count(ctx)
	if err != nil {
		return err
	}
	if credited == 0 {
		return nil
	}
	_, err = Debit(ctx, Posting{
		Currency: e.Payment.Currency, Scale: paymentScale(e.Payment.AmountScale, e.Payment.Provider), Amount: r.Amount,
		Key: fmt.Sprintf("refund:%d", r.ID), Ref: ref, Note: "Refund", Overdraw: true,
	})
	return err
}

// creditPaid credits a paid collect, and debits the channel's fee when its
// callback reported one. A workspace's own billing payments aren't its money,
// and what it collects on its own merchant account isn't money the platform
// holds for it, so neither may renew a plan or be withdrawn.
func creditPaid(ctx context.Context, p payments.Payment) error {
	if p.Source == "billing" {
		return nil
	}
	if tenancy.Enabled(ctx) && payments.MetaValue(p.Metadata, "product_source") != payments.CollectSourcePlatform {
		return nil
	}
	scale := paymentScale(p.AmountScale, p.Provider)
	ref := fmt.Sprintf("payment:%d", p.ID)
	if _, err := Credit(ctx, Posting{
		Currency: p.Currency, Scale: scale, Amount: p.Amount,
		Key: ref + ":paid", Ref: ref, Note: noteFor(p.Provider, p.Source, p.SourceID),
	}); err != nil {
		return err
	}
	fee, _ := strconv.ParseInt(strings.TrimSpace(payments.MetaValue(p.Metadata, "fee")), 10, 64)
	_, err := Debit(ctx, Posting{
		Currency: p.Currency, Scale: scale, Amount: fee,
		Key: ref + ":fee", Ref: ref, Note: "Channel fee",
	})
	return err
}

func settlePayoutSucceed(ctx context.Context, p payments.Payout) error {
	if p.Source == "wallet_withdrawal" {
		// Channel withdrawals reserve (debit) at approve; this is a no-op when
		// the hold already posted.
		return debitWithdrawalPayout(ctx, p)
	}
	tenantCtx, err := enterPayoutTenant(ctx, p)
	if err != nil {
		return err
	}
	ref := fmt.Sprintf("payout:%d", p.ID)
	_, err = Debit(tenantCtx, Posting{
		Currency: p.Currency, Scale: paymentScale(p.AmountScale, p.Provider), Amount: p.Amount,
		Key: ref + ":succeed", Ref: ref, Note: noteFor(p.Provider, p.Source, p.SourceID),
	})
	return err
}

func settlePayoutFailed(ctx context.Context, p payments.Payout) error {
	return reopenFailedWithdrawal(ctx, p)
}

func debitWithdrawalPayout(ctx context.Context, payout payments.Payout) error {
	id, err := strconv.ParseInt(strings.TrimSpace(payout.SourceID), 10, 64)
	if err != nil || id < 1 {
		return fmt.Errorf("wallet: invalid withdrawal payout source %q", payout.SourceID)
	}
	platform := tenancy.Platform(ctx)
	row, err := model.Find[WithdrawalRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != WithdrawalApproved || row.PayoutID == nil || *row.PayoutID != payout.ID {
		return nil
	}
	tenantID, err := strconv.ParseInt(strings.TrimSpace(payments.MetaValue(payout.Metadata, "tenant_id")), 10, 64)
	if err != nil || tenantID != row.TenantID {
		return fmt.Errorf("wallet: invalid tenant for withdrawal payout %d", payout.ID)
	}
	tenantCtx, err := enterTenant(ctx, tenantID)
	if err != nil {
		return err
	}
	key, err := withdrawalHoldKey(tenantCtx, row.ID)
	if err != nil {
		return err
	}
	_, err = Debit(tenantCtx, Posting{
		Currency: row.Currency, Scale: row.Scale, Amount: payments.ScaleAmount(row.Amount, row.Scale),
		Key: key, Ref: withdrawalRef(row.ID), Note: noteFor(payout.Provider, payout.Source, payout.SourceID),
	})
	return err
}

func reopenFailedWithdrawal(ctx context.Context, payout payments.Payout) error {
	if payout.Source != "wallet_withdrawal" {
		return nil
	}
	id, err := strconv.ParseInt(strings.TrimSpace(payout.SourceID), 10, 64)
	if err != nil || id < 1 {
		return fmt.Errorf("wallet: invalid withdrawal payout source %q", payout.SourceID)
	}
	platform := tenancy.Platform(ctx)
	row, err := model.Find[WithdrawalRequest](platform, id)
	if err != nil {
		return err
	}
	if row.Status != WithdrawalApproved || row.PayoutID == nil || *row.PayoutID != payout.ID {
		return nil
	}
	tenantCtx, err := enterTenant(ctx, row.TenantID)
	if err != nil {
		return err
	}
	if err := releaseWithdrawalHoldIfPosted(tenantCtx, row, ""); err != nil {
		return err
	}
	_, err = db.Table("wallet_withdrawal_requests").
		WhereEq("id", id).
		WhereEq("status", WithdrawalApproved).
		WhereEq("payout_id", payout.ID).
		Update(platform, db.Values{
			"status": WithdrawalPending, "payout_id": nil,
			"review_note": "", "reviewed_by": "", "reviewed_at": nil,
			"updated_at": date.Now(ctx),
		})
	return err
}

func releaseWithdrawalHoldIfPosted(tenantCtx context.Context, row WithdrawalRequest, actor string) error {
	key, err := withdrawalHoldKey(tenantCtx, row.ID)
	if err != nil {
		return err
	}
	n, err := db.Table("wallet_entries").WhereEq("key", key).Count(tenantCtx)
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	return releaseWithdrawalHold(tenantCtx, row, key, actor)
}

func enterPayoutTenant(ctx context.Context, payout payments.Payout) (context.Context, error) {
	raw := strings.TrimSpace(payments.MetaValue(payout.Metadata, "tenant_id"))
	if raw == "" {
		return ctx, nil
	}
	tenantID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || tenantID < 1 {
		return nil, fmt.Errorf("wallet: invalid payout tenant %q", raw)
	}
	return enterTenant(ctx, tenantID)
}

func enterTenant(ctx context.Context, tenantID int64) (context.Context, error) {
	tenant, err := model.Find[models.Tenant](tenancy.Platform(ctx), tenantID)
	if err != nil {
		return nil, err
	}
	return tenancy.Enter(ctx, tenant)
}

func paymentScale(stored int64, provider string) int64 {
	if stored > 0 {
		return stored
	}
	return payments.DefaultAmountScale(provider)
}

func noteFor(provider, source, sourceID string) string {
	note := provider
	if source != "" {
		note += " · " + source
	}
	if sourceID != "" {
		note += " " + sourceID
	}
	return note
}
