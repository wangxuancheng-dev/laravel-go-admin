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

// listeners feed the ledger from the payment core's events.
var listeners = []laravel.Listener{
	laravel.Listen(creditPaid),
	laravel.Listen(debitPayout),
	laravel.Listen(reopenFailedWithdrawal),
	laravel.Listen(debitRefund),
}

// creditPaid credits a paid collect, and debits the channel's fee when its
// callback reported one. A workspace's own billing payments aren't its money.
func creditPaid(ctx context.Context, e payments.Paid) error {
	p := e.Payment
	if p.Source == "billing" {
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

// debitPayout takes a finished payout out of the wallet.
func debitPayout(ctx context.Context, e payments.PayoutSucceedEvent) error {
	p := e.Payout
	if p.Source == "wallet_withdrawal" {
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
	ref := fmt.Sprintf("withdrawal:%d", row.ID)
	_, err = Debit(tenantCtx, Posting{
		Currency: row.Currency, Scale: row.Scale, Amount: payments.ScaleAmount(row.Amount, row.Scale),
		Key: ref, Ref: ref, Note: noteFor(payout.Provider, payout.Source, payout.SourceID),
	})
	return err
}

func reopenFailedWithdrawal(ctx context.Context, e payments.PayoutFailedEvent) error {
	payout := e.Payout
	if payout.Source != "wallet_withdrawal" {
		return nil
	}
	id, err := strconv.ParseInt(strings.TrimSpace(payout.SourceID), 10, 64)
	if err != nil || id < 1 {
		return fmt.Errorf("wallet: invalid withdrawal payout source %q", payout.SourceID)
	}
	_, err = db.Table("wallet_withdrawal_requests").
		WhereEq("id", id).
		WhereEq("status", WithdrawalApproved).
		WhereEq("payout_id", payout.ID).
		Update(tenancy.Platform(ctx), db.Values{
			"status": WithdrawalPending, "payout_id": nil,
			"review_note": "", "reviewed_by": "", "reviewed_at": nil,
			"updated_at": date.Now(ctx),
		})
	return err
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

// debitRefund takes refunded money back out once the channel confirms the
// refund. Pending and rejected refunds leave the ledger alone, so a
// rejection never needs a credit-back.
func debitRefund(ctx context.Context, e payments.Refunded) error {
	r := e.Refund
	if r.Status != payments.RefundSucceeded {
		return nil
	}
	if e.Payment.Source == "billing" {
		return nil
	}
	ref := fmt.Sprintf("payment:%d", e.Payment.ID)
	_, err := Debit(ctx, Posting{
		Currency: e.Payment.Currency, Scale: paymentScale(e.Payment.AmountScale, e.Payment.Provider), Amount: r.Amount,
		Key: fmt.Sprintf("refund:%d", r.ID), Ref: ref, Note: "Refund",
	})
	return err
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
