// Package gopay wires the plugins/gopay SDK kit into the app as payment
// providers (paypal, apple). Credentials are per-channel payment credentials.
package gopay

import (
	laravel "go.laravel.com"

	"app/internal/module"
	gopayplugin "plugins/gopay"
)

var Module = module.Module{
	Name: "gopay",
	Packages: func() []laravel.Package {
		return []laravel.Package{gopayplugin.New()}
	},
	PaymentProviders: []module.PaymentProvider{paypalProvider, appleProvider},
}
