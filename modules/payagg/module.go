// Package payagg wires the payment aggregator (plugins/payagg). Ocean / JustPay
// is the first channel; more drivers register beside it without new plugins.
package payagg

import (
	laravel "go.laravel.com"

	"app/internal/module"
	payaggplugin "plugins/payagg"
)

var Module = module.Module{
	Name: "payagg",
	Packages: func() []laravel.Package {
		return []laravel.Package{payaggplugin.New()}
	},
	PaymentProviders: []module.PaymentProvider{oceanProvider},
}
