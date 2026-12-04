// Package safeurl blocks webhook targets that resolve to private or metadata networks.
package safeurl

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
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

// nonPublic lists IPv4 ranges the standard library checks don't cover: "this
// network" and carrier-grade NAT, which reach internal hosts on some clouds.
var nonPublic = []*net.IPNet{
	mustCIDR("0.0.0.0/8"),
	mustCIDR("100.64.0.0/10"),
}

func mustCIDR(cidr string) *net.IPNet {
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(err)
	}
	return network
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	for _, network := range nonPublic {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

// Transport refuses to connect to a non-public address. CheckHTTP runs before
// the request, but the host is resolved again when dialing, so a DNS answer
// that changes in between (DNS rebinding) is caught here, at the address
// actually dialed. It ignores proxy settings so that check stays meaningful.
func Transport() http.RoundTripper {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: checkDial}
	return &http.Transport{
		DialContext:         dialer.DialContext,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: 10 * time.Second,
		IdleConnTimeout:     90 * time.Second,
	}
}

func checkDial(_, address string, _ syscall.RawConn) error {
	if TestingAllow != nil && TestingAllow("http://"+address) {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if !isPublicIP(net.ParseIP(host)) {
		return fmt.Errorf("refusing to connect to non-public address %s", host)
	}
	return nil
}
