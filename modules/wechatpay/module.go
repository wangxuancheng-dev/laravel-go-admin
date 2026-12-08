// Package wechatpay wires plugins/wechatpay into the app as a payment
// provider: Native / JSAPI / H5 checkout, order query and signed notifications
// through the payment core. Credentials are a payment credential on a product.
package wechatpay

import (
	laravel "go.laravel.com"

	"app/internal/module"
	wechatpayplugin "plugins/wechatpay"
)

var Module = module.Module{
	Name: "wechatpay",
	Packages: func() []laravel.Package {
		return []laravel.Package{wechatpayplugin.New()}
	},
	PaymentProviders: []module.PaymentProvider{provider},
}
