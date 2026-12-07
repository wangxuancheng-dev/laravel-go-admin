// Package stripe wires plugins/stripe into the app as a payment provider:
// Checkout, Portal, webhook notify, and Stripe dashboard customer links.
package stripe

import (
	laravel "go.laravel.com"

	"app/internal/module"
	stripeplugin "plugins/stripe"
)

var Module = module.Module{
	Name: "stripe",
	Packages: func() []laravel.Package {
		return []laravel.Package{stripeplugin.New()}
	},
	PaymentProviders: []module.PaymentProvider{provider},
}
