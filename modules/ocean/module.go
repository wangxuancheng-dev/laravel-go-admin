// Package ocean wires plugins/ocean into the app as a payment provider:
// collect, payout, query, balance and signed notifications through the
// payment core. Credentials are payment credentials on a product (or the
// first active Ocean credential for balance / legacy paths).
//
// It is a reference for writing a channel with payouts, not installed: nothing
// in bootstrap registers it, only its own tests do.
package ocean

import (
	"app/internal/module"
)

var Module = module.Module{
	Name:             "ocean",
	PaymentProviders: []module.PaymentProvider{provider},
}
