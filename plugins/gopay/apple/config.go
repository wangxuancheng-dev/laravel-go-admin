package apple

import (
	"strings"
)

// AmountScale is 1: IAP amounts are recorded as given on the payment row;
// settle matches by payment id + receipt validity, not by re-pricing.
const AmountScale int64 = 1

// Config is App Store Connect shared-secret settings for verifyReceipt.
// Credentials come from payment credentials (admin → Payments → Credentials),
// not environment variables.
type Config struct {
	SharedSecret string
	BundleID     string
	Sandbox      bool
	// VerifyURL overrides Apple's verifyReceipt host (tests). Empty uses
	// sandbox or production from Sandbox.
	VerifyURL string
}

// Enabled reports whether receipt verification can run.
func (c Config) Enabled() bool {
	return strings.TrimSpace(c.SharedSecret) != ""
}

// DefaultConfig returns an empty config.
func DefaultConfig() Config { return Config{} }

// FromEnv is an alias of DefaultConfig. Merchant secrets live in admin
// payment credentials, not environment variables.
func FromEnv() Config { return DefaultConfig() }

// ApplyParams overlays apple_* / form keys onto cfg.
func ApplyParams(cfg Config, params map[string]string) Config {
	if v := first(params, "apple_shared_secret", "api_secret", "shared_secret"); v != "" {
		cfg.SharedSecret = v
	}
	if v := first(params, "apple_bundle_id", "app_id", "bundle_id"); v != "" {
		cfg.BundleID = v
	}
	if v := first(params, "apple_verify_url", "gateway", "verify_url"); v != "" {
		cfg.VerifyURL = strings.TrimRight(v, "/")
	}
	if v := first(params, "apple_sandbox", "sandbox"); v != "" {
		cfg.Sandbox = strings.EqualFold(v, "true") || v == "1"
	}
	return cfg
}

// MapCredential turns the admin credential form into settle Params keys.
func MapCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cfg {
		switch k {
		case "api_secret", "shared_secret":
			out["apple_shared_secret"] = v
		case "app_id", "bundle_id":
			out["apple_bundle_id"] = v
		case "gateway", "verify_url":
			out["apple_verify_url"] = v
		case "sandbox":
			out["apple_sandbox"] = v
		default:
			out[k] = v
		}
	}
	return out
}

func first(params map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(params[k]); v != "" {
			return v
		}
	}
	return ""
}
