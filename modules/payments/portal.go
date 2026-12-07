package payments

import (
	"context"
	"fmt"

	"app/internal/module"
)

// Enabled reports whether the named provider is registered and configured.
func Enabled(name string) bool {
	provider := module.PaymentProviderNamed(name)
	if provider == nil {
		return false
	}
	if provider.Enabled != nil {
		return provider.Enabled()
	}
	return true
}

// Portal opens the provider's customer portal when it declares the capability.
func Portal(ctx context.Context, providerName, customerID, returnURL string) (module.PaymentCheckoutResult, error) {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.Portal == nil {
		return module.PaymentCheckoutResult{}, fmt.Errorf("payments: provider %q has no portal", providerName)
	}
	if provider.Enabled != nil && !provider.Enabled() {
		return module.PaymentCheckoutResult{}, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	return provider.Portal(ctx, customerID, returnURL)
}

// CustomerURL is the provider dashboard link for a customer, or empty.
func CustomerURL(providerName, customerID string) string {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.CustomerURL == nil || customerID == "" {
		return ""
	}
	return provider.CustomerURL(customerID)
}
