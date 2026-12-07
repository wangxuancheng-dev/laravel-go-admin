package payments

import (
	"context"
	"fmt"

	"app/internal/module"
)

// Query asks the provider for the current collect status.
func Query(ctx context.Context, providerName string, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.Query == nil {
		return module.PaymentQueryResult{}, fmt.Errorf("payments: provider %q has no query", providerName)
	}
	if provider.Enabled != nil && !provider.Enabled() {
		return module.PaymentQueryResult{}, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	return provider.Query(ctx, req)
}

// QueryPayout asks the provider for the current payout status.
func QueryPayout(ctx context.Context, providerName string, req module.PaymentQuery) (module.PaymentQueryResult, error) {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.PayoutQuery == nil {
		return module.PaymentQueryResult{}, fmt.Errorf("payments: provider %q has no payout query", providerName)
	}
	if provider.Enabled != nil && !provider.Enabled() {
		return module.PaymentQueryResult{}, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	return provider.PayoutQuery(ctx, req)
}

// Balance returns the provider's balances.
func Balance(ctx context.Context, providerName string) ([]module.PaymentBalance, error) {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.Balance == nil {
		return nil, fmt.Errorf("payments: provider %q has no balance", providerName)
	}
	if provider.Enabled != nil && !provider.Enabled() {
		return nil, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	return provider.Balance(ctx)
}
