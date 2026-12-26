// Package oplogcfg wires configurable operation-log redaction into oplog.
package oplogcfg

import (
	"context"
	"strings"

	"app/modules/privacy"
	"app/modules/settings"
	"app/oplog"
)

const KeyRedactKeys = "oplog_redact_keys"

func init() {
	oplog.ConfigureRedactKeys(Keys)
}

// Keys returns default redact fields plus any extras stored in settings, and
// contact details in a workspace that masks them.
func Keys(ctx context.Context) []string {
	keys := append([]string(nil), oplog.DefaultRedactKeys...)
	masked := privacy.Workspace(ctx)
	if masked.Phone {
		keys = append(keys, "phone")
	}
	if masked.Email {
		keys = append(keys, "email")
	}
	raw, err := settings.Get(ctx, KeyRedactKeys, "")
	if err != nil || strings.TrimSpace(raw) == "" {
		return keys
	}
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		seen[strings.ToLower(key)] = struct{}{}
	}
	for _, part := range strings.Split(raw, ",") {
		key := strings.ToLower(strings.TrimSpace(part))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	return keys
}

// Stored returns the configured extra keys (not including built-in defaults).
func Stored(ctx context.Context) string {
	raw, err := settings.Get(ctx, KeyRedactKeys, "")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(raw)
}
