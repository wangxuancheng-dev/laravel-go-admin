package middleware

import "strings"

// ParseTrustedProxies splits a TRUSTED_PROXIES value (comma-separated IPs/CIDRs,
// or "*"). Empty means do not trust X-Forwarded-* headers. Use "*" only when
// the load balancer replaces client-supplied X-Forwarded-For.
func ParseTrustedProxies(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
