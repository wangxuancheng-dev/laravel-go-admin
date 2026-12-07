// Package alipay is an Alipay OpenAPI client: page, wap and QR (precreate)
// trades, trade query, and RSA2 notification verification. The app module
// (modules/alipay) registers it as a payment provider; this package never
// imports app.
package alipay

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

// Register installs nothing on the framework: Alipay is driven through the
// app's payment-provider hook, not a framework driver.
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
