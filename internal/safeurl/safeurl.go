// Package safeurl blocks webhook targets that resolve to private or metadata networks.
package safeurl

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

var blockedHosts = map[string]bool{
	"localhost":                true,
	"metadata.google.internal": true,
	"metadata":                 true,
}

// TestingAllow, when non-nil, may short-circuit CheckHTTP for local httptest servers.
var TestingAllow func(raw string) bool

// CheckHTTP reports whether raw is an http(s) URL whose host resolves only to
// publicly routable addresses (no loopback, RFC1918, link-local, or metadata).
func CheckHTTP(raw string) error {
	if TestingAllow != nil && TestingAllow(raw) {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("URL must use http or https")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return fmt.Errorf("URL host is required")
	}
	if blockedHosts[host] || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("URL host is not allowed")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return fmt.Errorf("URL must not target a private or local address")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("URL host could not be resolved")
	}
	if len(ips) == 0 {
		return fmt.Errorf("URL host could not be resolved")
	}
	for _, ip := range ips {
		if !isPublicIP(ip) {
			return fmt.Errorf("URL must not target a private or local address")
		}
	}
	return nil
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	// Cloud metadata / link-local (IPv4 169.254.0.0/16 is link-local; keep explicit for clarity).
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 169 && ip4[1] == 254 {
		return false
	}
	return true
}
