// Package wechatpay is a WeChat Pay APIv3 client: Native (QR), JSAPI and H5
// orders, order query, and notification verification. The app module
// (modules/wechatpay) registers it as a payment provider; this package never
// imports app.
package wechatpay

import laravel "go.laravel.com"

// Package is the installable package. Credentials are read per call from the
// environment (or from a payment credential the app passes in); Register only
// confirms the package is installed.
type Package struct {
	configure []func(*Config)
}

// New returns the package. Configure functions run when ConfigFrom is used.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register installs nothing on the framework: WeChat Pay is driven through
// the app's payment-provider hook, not a framework driver.
func (p *Package) Register(app *laravel.Registrar) error {
	return nil
}

// ConfigFrom reads env and applies the package's configure functions.
func (p *Package) ConfigFrom() Config {
	cfg := FromEnv()
	for _, configure := range p.configure {
		configure(&cfg)
	}
	return cfg
}
