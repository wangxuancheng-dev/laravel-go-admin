package paypal

import (
	"strings"
)

// AmountScale maps major currency units to minor units on the payment row
// (USD dollars → cents). PayPal's API takes a major-unit decimal string.
const AmountScale int64 = 100

// Config is one PayPal REST app. Credentials come from payment credentials
// (admin → Payments → Credentials), not environment variables.
type Config struct {
	ClientID  string
	Secret    string
	WebhookID string
	// Sandbox selects PayPal's sandbox API when true.
	Sandbox bool
	// APIBase overrides the SDK host (tests / proxies). Empty uses sandbox or live.
	APIBase string
}

// Enabled reports whether checkout credentials are complete.
func (c Config) Enabled() bool {
	return strings.TrimSpace(c.ClientID) != "" && strings.TrimSpace(c.Secret) != ""
}

// DefaultConfig returns an empty config.
func DefaultConfig() Config { return Config{} }

// FromEnv is an alias of DefaultConfig. Merchant secrets live in admin
// payment credentials, not environment variables.
func FromEnv() Config { return DefaultConfig() }

// ApplyParams overlays paypal_* / form keys onto cfg.
func ApplyParams(cfg Config, params map[string]string) Config {
	if v := first(params, "paypal_client_id", "client_id"); v != "" {
		cfg.ClientID = v
	}
	if v := first(params, "paypal_secret", "api_secret", "secret"); v != "" {
		cfg.Secret = v
	}
	if v := first(params, "paypal_webhook_id", "webhook_id"); v != "" {
		cfg.WebhookID = v
	}
	if v := first(params, "paypal_api_base", "gateway", "api_base"); v != "" {
		cfg.APIBase = strings.TrimRight(v, "/")
	}
	if v := first(params, "paypal_sandbox", "sandbox"); v != "" {
		cfg.Sandbox = strings.EqualFold(v, "true") || v == "1"
	}
	return cfg
}

// MapCredential turns the admin credential form into Collect Params keys.
func MapCredential(cfg map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cfg {
		switch k {
		case "client_id", "merchant_sn":
			out["paypal_client_id"] = v
		case "api_secret", "secret":
			out["paypal_secret"] = v
		case "webhook_id":
			out["paypal_webhook_id"] = v
		case "gateway", "api_base":
			out["paypal_api_base"] = v
		case "sandbox":
			out["paypal_sandbox"] = v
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
