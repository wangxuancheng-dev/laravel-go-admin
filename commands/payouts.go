package commands

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
)

// SettlePayout is the way out for a payout the channel never answers about: an
// operator looks it up in the channel's dashboard and records what they found.
type SettlePayout struct{}

func (*SettlePayout) Name() string { return "payout:settle" }
func (*SettlePayout) Description() string {
	return "Record how a payout stuck in progress ended, as the channel's dashboard shows it"
}

func (*SettlePayout) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "ID", Description: "The payout's ID", Required: true},
		{Name: "OUTCOME", Description: "succeed (the money was paid) or failed (it was not; it returns to the wallet)", Required: true},
	}
}

func (*SettlePayout) Run(ctx context.Context, c *console.Console) error {
	id, err := strconv.ParseInt(c.Args[0], 10, 64)
	if err != nil || id < 1 {
		return fmt.Errorf("invalid payout ID %q", c.Args[0])
	}
	outcome := c.Args[1]
	if outcome != payments.PayoutSucceed && outcome != payments.PayoutFailed {
		return errors.New("the outcome must be succeed or failed")
	}
	if _, err := payments.ApplyPayoutUpdate(tenancy.Platform(ctx), module.PaymentUpdate{PaymentID: id, Status: outcome}); err != nil {
		return err
	}
	c.Successf("Payout %d recorded as %s.", id, outcome)
	return nil
}
