package payments

import "context"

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
var refundedHooks []RefundedHook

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
	refundedHooks = append(refundedHooks, hook)
}

func runPaidHooks(ctx context.Context, payment Payment) error {
	for _, hook := range paidHooks {
		if err := hook(ctx, payment); err != nil {
			return err
		}
	}
	return nil
}

func runFailedHooks(ctx context.Context, payment Payment) error {
	for _, hook := range failedHooks {
		if err := hook(ctx, payment); err != nil {
			return err
		}
	}
	return nil
}

func runPayoutSucceedHooks(ctx context.Context, payout Payout) error {
	for _, hook := range payoutSucceedHooks {
		if err := hook(ctx, payout); err != nil {
			return err
		}
	}
	return nil
}

func runPayoutFailedHooks(ctx context.Context, payout Payout) error {
	for _, hook := range payoutFailedHooks {
		if err := hook(ctx, payout); err != nil {
			return err
		}
	}
	return nil
}

func runRefundedHooks(ctx context.Context, payment Payment, refund Refund) error {
	if refund.Status != RefundSucceeded {
		return nil
	}
	for _, hook := range refundedHooks {
		if err := hook(ctx, payment, refund); err != nil {
			return err
		}
	}
	return nil
}
