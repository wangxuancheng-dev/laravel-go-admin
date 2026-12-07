package wallet

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	laravel "go.laravel.com"

	"app/modules/payments"
)

// listeners feed the ledger from the payment core's events.
var listeners = []laravel.Listener{
	laravel.Listen(creditPaid),
	laravel.Listen(debitPayout),
	laravel.Listen(debitRefund),
}

// creditPaid credits a paid collect, and debits the channel's fee when its
// callback reported one. A workspace's own billing payments aren't its money.
func creditPaid(ctx context.Context, e payments.Paid) error {
	p := e.Payment
	if p.Source == "billing" {
		return nil
	}
	scale := payments.DefaultAmountScale(p.Provider)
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
	ref := fmt.Sprintf("payout:%d", p.ID)
	_, err := Debit(ctx, Posting{
		Currency: p.Currency, Scale: payments.DefaultAmountScale(p.Provider), Amount: p.Amount,
		Key: ref + ":succeed", Ref: ref, Note: noteFor(p.Provider, p.Source, p.SourceID),
	})
	return err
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
		Currency: e.Payment.Currency, Scale: payments.DefaultAmountScale(e.Payment.Provider), Amount: r.Amount,
		Key: fmt.Sprintf("refund:%d", r.ID), Ref: ref, Note: "Refund",
	})
	return err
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
