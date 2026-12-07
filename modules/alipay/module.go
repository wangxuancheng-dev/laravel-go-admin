// Package alipay wires plugins/alipay into the app as a payment provider:
// page / wap / QR checkout, trade query and RSA2-signed notifications through
// the payment core. Credentials are ALIPAY_* env or a payment credential on a
// product.
package alipay

import (
	laravel "go.laravel.com"

	"app/internal/module"
	alipayplugin "plugins/alipay"
)

var Module = module.Module{
	Name: "alipay",
	Packages: func() []laravel.Package {
		return []laravel.Package{alipayplugin.New()}
	},
	PaymentProviders: []module.PaymentProvider{provider},
}
