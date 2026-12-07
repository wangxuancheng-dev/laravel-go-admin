package payments

import (
	"context"
	"encoding/json"

	"go.laravel.com/crypt"

	"app/internal/module"
)

// CredentialConfig is the decrypted provider config JSON.
type CredentialConfig map[string]string

func SealConfig(ctx context.Context, cfg CredentialConfig) (string, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return crypt.EncryptString(ctx, string(raw))
}

func OpenConfig(ctx context.Context, sealed string) (CredentialConfig, error) {
	if sealed == "" {
		return CredentialConfig{}, nil
	}
	plain, err := crypt.DecryptString(ctx, sealed)
	if err != nil {
		return nil, err
	}
	var cfg CredentialConfig
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = CredentialConfig{}
	}
	return cfg, nil
}

// ProviderParams merges credential fields into checkout/payout Params for drivers.
// Mapping comes from the registered PaymentProvider; unknown providers copy as-is.
func ProviderParams(provider string, cfg CredentialConfig, base map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	mapped := map[string]string{}
	if p := module.PaymentProviderNamed(provider); p != nil && p.MapCredential != nil {
		mapped = p.MapCredential(cfg)
	} else {
		for k, v := range cfg {
			mapped[k] = v
		}
	}
	for k, v := range mapped {
		out[k] = v
	}
	return out
}

func ScaleAmount(majorOrMinor int64, scale int64) int64 {
	if scale <= 1 {
		return majorOrMinor
	}
	return majorOrMinor * scale
}
