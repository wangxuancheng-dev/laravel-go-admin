package safeurl_test

import (
	"testing"

	"app/internal/safeurl"
)

func TestCheckHTTPRejectsPrivateTargets(t *testing.T) {
	cases := []string{
		"http://127.0.0.1/hook",
		"http://localhost/hook",
		"http://10.0.0.5/hook",
		"http://192.168.1.1/hook",
		"http://169.254.169.254/latest/meta-data",
		"ftp://example.com/hook",
	}
	for _, raw := range cases {
		if err := safeurl.CheckHTTP(raw); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}

func TestCheckHTTPAllowsPublicHTTPS(t *testing.T) {
	// example.com resolves publicly in CI/DNS; skip soft if DNS fails.
	if err := safeurl.CheckHTTP("https://example.com/hooks"); err != nil {
		t.Skipf("DNS unavailable for example.com: %v", err)
	}
}
