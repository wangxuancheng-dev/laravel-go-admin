package ocean

import (
	"strings"
)

// Config is merchant credentials the host fills from admin payment credentials.
type Config struct {
	MerchantSn string
	APISecret  string
	Gateway    string
}

// Enabled reports whether collect/payout credentials are complete.
func (c Config) Enabled() bool {
	return c.MerchantSn != "" && c.APISecret != "" && c.Gateway != ""
}

// DefaultConfig returns an empty Ocean config (no non-secret defaults).
func DefaultConfig() Config { return Config{} }

// FromEnv is an alias of DefaultConfig. Merchant secrets live in admin
// payment credentials, not environment variables.
func FromEnv() Config { return DefaultConfig() }

// ApplyParams overlays ocean_* params onto cfg.
func ApplyParams(cfg Config, params map[string]string) Config {
	if v := strings.TrimSpace(params["ocean_merchant_sn"]); v != "" {
		cfg.MerchantSn = v
	}
	if v := strings.TrimSpace(params["ocean_api_secret"]); v != "" {
		cfg.APISecret = v
	}
	if v := strings.TrimSpace(params["ocean_gateway"]); v != "" {
		cfg.Gateway = strings.TrimRight(v, "/")
	}
	return cfg
}

// MapCredential turns the admin credential form into Collect/Payout Params keys.
func MapCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cfg {
		switch k {
		case "merchant_sn":
			out["ocean_merchant_sn"] = v
		case "api_secret":
			out["ocean_api_secret"] = v
		case "gateway":
			out["ocean_gateway"] = v
		default:
			out[k] = v
		}
	}
	return out
}
