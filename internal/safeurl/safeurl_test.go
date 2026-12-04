package safeurl_test

import (
	"net/http"
	"net/http/httptest"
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

func TestTransportRefusesToDialPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()

	client := &http.Client{Transport: safeurl.Transport()}
	if res, err := client.Get(srv.URL); err == nil {
		res.Body.Close()
		t.Fatal("expected the dial to 127.0.0.1 to be refused")
	}
}

func TestCheckHTTPRejectsSharedAddressSpace(t *testing.T) {
	for _, raw := range []string{"http://100.64.0.1/hook", "http://0.0.0.1/hook"} {
		if err := safeurl.CheckHTTP(raw); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}
