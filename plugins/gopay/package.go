// Package gopay is an SDK kit plugin wrapping github.com/go-pay/gopay.
// Channel adapters live in subpackages (paypal, apple, …); the app module
// registers each as its own PaymentProvider. This package never imports app.
package gopay

import laravel "go.laravel.com"

// Package is the installable package. Channel credentials live in the app's
// payment_credentials table; Register only confirms the kit is installed.
type Package struct{}

// New returns the kit package.
func New() *Package { return &Package{} }

// Register installs nothing on the framework: channels are driven through
// the app's payment-provider hook, not a framework driver.
func (p *Package) Register(app *laravel.Registrar) error {
	return nil
}
