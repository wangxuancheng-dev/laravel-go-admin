// Package safeurl blocks webhook targets that resolve to private or metadata networks.
package safeurl

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
)

var blockedHosts = map[string]bool{
	"localhost":                true,
	"metadata.google.internal": true,
	"metadata":                 true,
}

// TestingAllow, when non-nil, may short-circuit CheckHTTP for local httptest servers.
// Prefer [AllowForTest] in parallel tests; assigning this races with other tests.
var TestingAllow func(raw string) bool

var (
	testAllowMu sync.Mutex
	testAllows  = map[string]int{}
)

// AllowForTest permits raw (and http(s)://host dial forms) until revoke runs.
// Safe under t.Parallel(); multiple tests may allow overlapping URLs.
func AllowForTest(raw string) (revoke func()) {
	keys := testAllowKeys(raw)
	testAllowMu.Lock()
	for _, k := range keys {
		testAllows[k]++
	}
	testAllowMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			testAllowMu.Lock()
			for _, k := range keys {
				if testAllows[k] <= 1 {
					delete(testAllows, k)
					continue
				}
				testAllows[k]--
			}
			testAllowMu.Unlock()
		})
	}
}

func testAllowKeys(raw string) []string {
	seen := map[string]bool{raw: true}
	keys := []string{raw}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return keys
	}
	for _, k := range []string{"http://" + u.Host, "https://" + u.Host, u.Scheme + "://" + u.Host} {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	return keys
}

// TestingAllowed reports whether raw is allowed by [TestingAllow] or [AllowForTest].
func TestingAllowed(raw string) bool {
	if TestingAllow != nil && TestingAllow(raw) {
		return true
	}
	testAllowMu.Lock()
	defer testAllowMu.Unlock()
	return testAllows[raw] > 0
}

// CheckHTTP reports whether raw is an http(s) URL whose host resolves only to
// publicly routable addresses (no loopback, RFC1918, link-local, or metadata).
func CheckHTTP(raw string) error {
	if err := CheckHTTPHost(raw); err != nil {
		return err
	}
	if TestingAllowed(raw) {
		return nil
	}
	u, _ := url.Parse(raw)
	host := strings.ToLower(u.Hostname())
	if net.ParseIP(host) != nil {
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

// CheckHTTPHost is CheckHTTP without DNS: it rejects non-http(s) URLs, blocked
// host names, and literal private/metadata addresses. Use it for admin-saved
// payment gateways where the host may not resolve yet; pair with [Transport]
// on the outbound client so DNS rebinding is still refused at dial time.
func CheckHTTPHost(raw string) error {
	if TestingAllowed(raw) {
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
	if ip := net.ParseIP(host); ip != nil && !isPublicIP(ip) {
		return fmt.Errorf("URL must not target a private or local address")
	}
	return nil
}

// CheckObjectStore validates an S3-compatible endpoint. Self-hosted MinIO often
// lives on private or loopback addresses, so those are allowed; cloud metadata
// and other link-local targets are still refused. Hostnames are resolved so a
// name that points at metadata is rejected before ProbeStorage dials.
func CheckObjectStore(raw string) error {
	if TestingAllowed(raw) {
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
		if !isObjectStoreIP(ip) {
			return fmt.Errorf("URL must not target a metadata or link-local address")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("URL host could not be resolved")
	}
	for _, ip := range ips {
		if !isObjectStoreIP(ip) {
			return fmt.Errorf("URL must not target a metadata or link-local address")
		}
	}
	return nil
}

func isObjectStoreIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	for _, network := range nonPublic {
		if network.Contains(ip) {
			return false
		}
	}
	for _, network := range objectStoreBlocked {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

// nonPublic lists IPv4 ranges the standard library checks don't cover: "this
// network" and carrier-grade NAT, which reach internal hosts on some clouds.
var nonPublic = []*net.IPNet{
	mustCIDR("0.0.0.0/8"),
	mustCIDR("100.64.0.0/10"),
}

// objectStoreBlocked is refused even when private addresses are allowed for
// MinIO (AWS IMDS IPv6 lives in ULA space).
var objectStoreBlocked = []*net.IPNet{
	mustCIDR("fd00:ec2::/32"),
}

// ObjectStoreTransport refuses dials to metadata / link-local addresses while
// still allowing private and loopback MinIO endpoints. Pair with
// CheckObjectStore; the framework S3 client does not take a custom transport,
// so this is for preflight probes and any host-owned HTTP to the endpoint.
func ObjectStoreTransport() http.RoundTripper {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: checkObjectStoreDial}
	return &http.Transport{
		DialContext:         dialer.DialContext,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: 10 * time.Second,
		IdleConnTimeout:     90 * time.Second,
	}
}

func checkObjectStoreDial(_, address string, _ syscall.RawConn) error {
	if TestingAllowed("http://" + address) {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if !isObjectStoreIP(net.ParseIP(host)) {
		return fmt.Errorf("refusing to connect to metadata or link-local address %s", host)
	}
	return nil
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
	if TestingAllowed("http://" + address) {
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
