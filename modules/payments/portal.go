package payments

import (
	"context"
	"fmt"

	"app/internal/module"
)

// Enabled reports whether the named provider is registered and configured
// for ctx (Configured when set, else Enabled).
func Enabled(ctx context.Context, name string) bool {
	provider := module.PaymentProviderNamed(name)
	if provider == nil {
		return false
	}
	if provider.Configured != nil {
		return provider.Configured(ctx)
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
	if !Enabled(ctx, providerName) {
		return module.PaymentCheckoutResult{}, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	return provider.Portal(ctx, customerID, returnURL)
}

// Invoices lists the customer's invoices when the provider declares them.
func Invoices(ctx context.Context, providerName, customerID string) ([]module.PaymentInvoice, error) {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.Invoices == nil {
		return nil, fmt.Errorf("payments: provider %q has no invoices", providerName)
	}
	if !Enabled(ctx, providerName) {
		return nil, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	return provider.Invoices(ctx, customerID)
}

// CustomerURL is the provider dashboard link for a customer, or empty.
func CustomerURL(providerName, customerID string) string {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.CustomerURL == nil || customerID == "" {
		return ""
	}
	return provider.CustomerURL(customerID)
}
