package payments

import (
	"fmt"
	"sort"
	"strings"

	"app/internal/module"
)

// ProviderOption is one registered channel for admin forms.
type ProviderOption struct {
	Name         string                          `json:"name"`
	AmountScale  int64                           `json:"amount_scale"`
	Capabilities []string                        `json:"capabilities"`
	Fields       []module.PaymentCredentialField `json:"fields"`
}

// RegisteredProviders lists PaymentProviders sorted by name.
func RegisteredProviders() []ProviderOption {
	all := module.PaymentProviders()
	out := make([]ProviderOption, 0, len(all))
	for _, p := range all {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		scale := p.AmountScale
		if scale <= 0 {
			scale = 1
		}
		caps := append([]string{}, p.Capabilities...)
		fields := append([]module.PaymentCredentialField{}, p.CredentialFields...)
		if fields == nil {
			fields = []module.PaymentCredentialField{}
		}
		out = append(out, ProviderOption{
			Name: name, AmountScale: scale, Capabilities: caps, Fields: fields,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ProviderCredentialFields returns the admin fields for a provider, or nil.
func ProviderCredentialFields(provider string) []module.PaymentCredentialField {
	for _, o := range RegisteredProviders() {
		if o.Name == provider {
			return o.Fields
		}
	}
	return nil
}

// ProviderNames returns registered provider names for validation.
func ProviderNames() []string {
	opts := RegisteredProviders()
	names := make([]string, 0, len(opts))
	for _, o := range opts {
		names = append(names, o.Name)
	}
	return names
}

func knownProvider(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, n := range ProviderNames() {
		if n == name {
			return true
		}
	}
	return false
}

func ValidateProvider(provider string) error {
	if knownProvider(provider) {
		return nil
	}
	return fmt.Errorf("unknown payment provider %q", provider)
}

func DefaultAmountScale(provider string) int64 {
	if p := module.PaymentProviderNamed(provider); p != nil && p.AmountScale > 0 {
		return p.AmountScale
	}
	return 1
}

// NotifyURL builds the unified collect callback for a provider.
func NotifyURL(root, provider string) string {
	return strings.TrimRight(root, "/") + "/payments/" + provider + "/notify"
}

// PayoutNotifyURL builds the unified payout callback for a provider.
func PayoutNotifyURL(root, provider string) string {
	return strings.TrimRight(root, "/") + "/payments/" + provider + "/payout/notify"
}
