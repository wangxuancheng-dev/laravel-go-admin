package oplog

import (
	"context"
	"strings"
)

// Redacted is stored in place of sensitive field values in operation logs.
const Redacted = "[redacted]"

// DefaultRedactKeys are always stripped from logged parameters. Console
// operators can add more via login-security settings (oplog_redact_keys).
// Matching is case-insensitive on the leaf key, and also on keys that end
// with "_" plus a listed name (smtp_password matches password).
var DefaultRedactKeys = []string{
	"password",
	"password_confirmation",
	"current_password",
	"admin_password",
	"secret",
	"client_secret",
	"token",
	"access_token",
	"refresh_token",
	"api_key",
	"private_key",
	"database_url",
	"totp_secret",
	// Where a wallet withdrawal is paid.
	"account_no",
	"reference",
}

// loadRedactKeys returns the effective redact key list for ctx. Bootstrap
// replaces this so keys can be loaded from settings without an import cycle.
var loadRedactKeys = func(context.Context) []string {
	return append([]string(nil), DefaultRedactKeys...)
}

// ConfigureRedactKeys sets how the middleware loads configurable redact keys.
func ConfigureRedactKeys(fn func(context.Context) []string) {
	if fn != nil {
		loadRedactKeys = fn
	}
}

func redactKeys(ctx context.Context) map[string]struct{} {
	set := make(map[string]struct{}, len(DefaultRedactKeys)+8)
	for _, key := range loadRedactKeys(ctx) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key != "" {
			set[key] = struct{}{}
		}
	}
	return set
}

func sensitiveKey(key string, keys map[string]struct{}) bool {
	lower := strings.ToLower(key)
	if _, hit := keys[lower]; hit {
		return true
	}
	for name := range keys {
		if strings.HasSuffix(lower, "_"+name) {
			return true
		}
	}
	return false
}

// RedactMap returns a deep copy of data with matching leaf keys replaced.
func RedactMap(data map[string]any, keys map[string]struct{}) map[string]any {
	if data == nil {
		return nil
	}
	out := make(map[string]any, len(data))
	for key, value := range data {
		if sensitiveKey(key, keys) {
			out[key] = Redacted
			continue
		}
		out[key] = redactValue(value, keys)
	}
	return out
}

func redactValue(value any, keys map[string]struct{}) any {
	switch v := value.(type) {
	case map[string]any:
		return RedactMap(v, keys)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redactValue(item, keys)
		}
		return out
	default:
		return value
	}
}
