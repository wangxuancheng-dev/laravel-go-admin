package payments

import "context"

// PaidHook runs after a payment is settled paid. Hooks must be idempotent:
// retries call them again when a side effect may have failed after settle.
type PaidHook func(context.Context, Payment) error

var paidHooks []PaidHook

// OnPaid registers work that must complete after a payment is marked paid
// (plan renewals, for example). Prefer this over event listeners when a
// failed side effect should fail the notify so the channel retries.
func OnPaid(hook PaidHook) {
	paidHooks = append(paidHooks, hook)
}

func runPaidHooks(ctx context.Context, payment Payment) error {
	for _, hook := range paidHooks {
		if err := hook(ctx, payment); err != nil {
			return err
		}
	}
	return nil
}
