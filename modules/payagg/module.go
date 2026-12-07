// Package payagg wires the portable plugins/payagg drivers into this app's
// PaymentProvider hooks. Importing a driver package registers it; this module
// adapts every registered driver for modules/payments.
package payagg

import (
	"app/internal/module"

	payaggplugin "plugins/payagg"
	_ "plugins/payagg/justpay" // register JustPay driver (JUSTPAY_*)
	_ "plugins/payagg/ocean"   // register Ocean / JustPay driver (OCEAN_*)
)

// Module exposes each registered payagg driver as a PaymentProvider.
var Module = module.Module{
	Name:             "payagg",
	PaymentProviders: providersFromDrivers(),
}

func providersFromDrivers() []module.PaymentProvider {
	all := payaggplugin.All()
	out := make([]module.PaymentProvider, 0, len(all))
	for _, d := range all {
		out = append(out, adapt(d))
	}
	return out
}
