package stripe

import (
	"strconv"
	"strings"
)

const defaultAPIBase = "https://api.stripe.com"

// DefaultConfig returns non-secret Stripe defaults (production API host).
func DefaultConfig() Config {
	return Config{APIBase: defaultAPIBase}
}

// ApplyParams overlays credential / checkout params onto cfg.
// Keys: secret_key, webhook_secret, api_base, automatic_tax, success_url, cancel_url.
func ApplyParams(cfg Config, params map[string]string) Config {
	if v := strings.TrimSpace(params["secret_key"]); v != "" {
		cfg.SecretKey = v
	}
	if v := strings.TrimSpace(params["webhook_secret"]); v != "" {
		cfg.WebhookSecret = v
	}
	if v := strings.TrimSpace(params["api_base"]); v != "" {
		cfg.APIBase = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(params["success_url"]); v != "" {
		cfg.SuccessURL = v
	}
	if v := strings.TrimSpace(params["cancel_url"]); v != "" {
		cfg.CancelURL = v
	}
	if v := strings.TrimSpace(params["automatic_tax"]); v != "" {
		cfg.AutomaticTax, _ = strconv.ParseBool(v)
	}
	if cfg.APIBase == "" {
		cfg.APIBase = defaultAPIBase
	}
	return cfg
}
