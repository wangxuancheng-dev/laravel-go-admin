package payments

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Settling a row sets its hooks_due with the status, and it is cleared once
// every hook has succeeded: RetryHooks runs the ones left behind by an error or
// a crash, since the channel may never ask again.

// PaidHook runs after a payment is settled paid. Hooks must be idempotent:
// retries call them again when a side effect may have failed after settle.
type PaidHook func(context.Context, Payment) error

// FailedHook runs after a payment is settled failed.
type FailedHook func(context.Context, Payment) error

// PayoutHook runs after a payout reaches a terminal status.
type PayoutHook func(context.Context, Payout) error

// RefundedHook runs after a refund succeeds. Hooks must be idempotent.
type RefundedHook func(context.Context, Payment, Refund) error

var paidHooks []PaidHook
var failedHooks []FailedHook
var payoutSucceedHooks []PayoutHook
var payoutFailedHooks []PayoutHook
var refundedHooks []func(context.Context, Refunded) error

// OnPaid registers work that must complete after a payment is marked paid
// (plan renewals, for example). Prefer this over event listeners when a
// failed side effect should fail the notify so the channel retries.
func OnPaid(hook PaidHook) {
	paidHooks = append(paidHooks, hook)
}

// OnFailed registers work after a payment is marked failed.
func OnFailed(hook FailedHook) {
	failedHooks = append(failedHooks, hook)
}

// OnPayoutSucceed registers work after a payout is marked succeeded.
func OnPayoutSucceed(hook PayoutHook) {
	payoutSucceedHooks = append(payoutSucceedHooks, hook)
}

// OnPayoutFailed registers work after a payout is marked failed.
func OnPayoutFailed(hook PayoutHook) {
	payoutFailedHooks = append(payoutFailedHooks, hook)
}

// OnRefunded registers work after a refund succeeds (wallet debit, for example).
func OnRefunded(hook RefundedHook) {
	refundedHooks = append(refundedHooks, func(ctx context.Context, e Refunded) error {
		return hook(ctx, e.Payment, e.Refund)
	})
}

func runPaidHooks(ctx context.Context, payment Payment) error {
	return runHooks(ctx, "payments", payment.ID, paidHooks, payment)
}

func runFailedHooks(ctx context.Context, payment Payment) error {
	return runHooks(ctx, "payments", payment.ID, failedHooks, payment)
}

func runPayoutSucceedHooks(ctx context.Context, payout Payout) error {
	return runHooks(ctx, "payouts", payout.ID, payoutSucceedHooks, payout)
}

func runPayoutFailedHooks(ctx context.Context, payout Payout) error {
	return runHooks(ctx, "payouts", payout.ID, payoutFailedHooks, payout)
}

func runRefundedHooks(ctx context.Context, payment Payment, refund Refund) error {
	if refund.Status != RefundSucceeded {
		return nil
	}
	// A refund takes back only what was credited, so what being paid still
	// owes comes first.
	if payment.HooksDue {
		if err := runPaidHooks(ctx, payment); err != nil {
			return err
		}
	}
	return runHooks(ctx, "payment_refunds", refund.ID, refundedHooks, Refunded{Payment: payment, Refund: refund})
}

// runHooks calls every hook, whatever the others answer, and clears the row's
// hooks_due once all of them succeeded.
func runHooks[H ~func(context.Context, T) error, T any](ctx context.Context, table string, id int64, hooks []H, settled T) error {
	var errs []error
	for _, hook := range hooks {
		errs = append(errs, hook(ctx, settled))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	_, err := db.Table(table).WhereEq("id", id).WhereEq("hooks_due", true).Update(ctx, db.Values{"hooks_due": false})
	return err
}

// RetryHooks runs the hooks that settled payments, refunds and payouts still
// owe olderThan after they were settled or last retried.
func RetryHooks(ctx context.Context, olderThan time.Duration, limit int) (ReconcileResult, error) {
	var result ReconcileResult
	before := date.Now(ctx).Add(-olderThan)
	retry := func(table string, id int64, run func() error) error {
		result.Checked++
		if err := markChecked(ctx, table, id); err != nil {
			return err
		}
		if err := run(); err != nil {
			result.Failed++
			slog.ErrorContext(ctx, "Work owed by a settled record failed again.", "table", table, "id", id, "error", err)
			return nil
		}
		result.Updated++
		return nil
	}

	owing, err := model.Query[Payment]().Where("hooks_due", "=", true).Where("updated_at", "<=", before).
		OrderBy("updated_at").OrderBy("id").Limit(limit).Get(ctx)
	if err != nil {
		return result, err
	}
	for _, payment := range owing {
		if err := retry("payments", payment.ID, func() error {
			if payment.Status == StatusFailed {
				return runFailedHooks(ctx, payment)
			}
			return runPaidHooks(ctx, payment)
		}); err != nil {
			return result, err
		}
	}

	refunds, err := model.Query[Refund]().Where("hooks_due", "=", true).Where("updated_at", "<=", before).
		OrderBy("updated_at").OrderBy("id").Limit(limit).Get(ctx)
	if err != nil {
		return result, err
	}
	for _, refund := range refunds {
		if err := retry("payment_refunds", refund.ID, func() error {
			payment, err := model.Find[Payment](ctx, refund.PaymentID)
			if err != nil {
				return err
			}
			if payment, err = syncRefundedStatus(ctx, payment); err != nil {
				return err
			}
			return runRefundedHooks(ctx, payment, refund)
		}); err != nil {
			return result, err
		}
	}

	payouts, err := model.Query[Payout]().Where("hooks_due", "=", true).Where("updated_at", "<=", before).
		OrderBy("updated_at").OrderBy("id").Limit(limit).Get(ctx)
	if err != nil {
		return result, err
	}
	for _, payout := range payouts {
		if err := retry("payouts", payout.ID, func() error {
			if payout.Status == PayoutFailed {
				return runPayoutFailedHooks(ctx, payout)
			}
			return runPayoutSucceedHooks(ctx, payout)
		}); err != nil {
			return result, err
		}
	}
	return result, nil
}
