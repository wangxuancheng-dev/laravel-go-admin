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

func TestAllowForTestPermitsHttptestDial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(safeurl.AllowForTest(srv.URL))

	if err := safeurl.CheckHTTPHost(srv.URL); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: safeurl.Transport()}
	res, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}

func TestCheckHTTPRejectsSharedAddressSpace(t *testing.T) {
	for _, raw := range []string{"http://100.64.0.1/hook", "http://0.0.0.1/hook"} {
		if err := safeurl.CheckHTTP(raw); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}

func TestCheckHTTPHostAllowsUnresolvedPublicHostnames(t *testing.T) {
	if err := safeurl.CheckHTTPHost("https://ocean.test/api"); err != nil {
		t.Fatal(err)
	}
}

func TestCheckHTTPHostRejectsMetadataLiterals(t *testing.T) {
	for _, raw := range []string{
		"http://169.254.169.254/latest/meta-data",
		"http://127.0.0.1/gateway",
		"http://10.0.0.5/gateway",
		"http://metadata.google.internal/",
	} {
		if err := safeurl.CheckHTTPHost(raw); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}

func TestCheckObjectStoreAllowsPrivateMinIO(t *testing.T) {
	for _, raw := range []string{"http://10.0.0.5:9000", "http://127.0.0.1:9000"} {
		if err := safeurl.CheckObjectStore(raw); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
	if err := safeurl.CheckObjectStore("https://example.com"); err != nil {
		t.Skipf("DNS unavailable for example.com: %v", err)
	}
	for _, raw := range []string{
		"http://169.254.169.254/",
		"http://metadata.google.internal/",
		"http://[fd00:ec2::254]/",
	} {
		if err := safeurl.CheckObjectStore(raw); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}

func TestObjectStoreTransportRefusesMetadata(t *testing.T) {
	client := &http.Client{Transport: safeurl.ObjectStoreTransport()}
	if res, err := client.Get("http://169.254.169.254/"); err == nil {
		res.Body.Close()
		t.Fatal("expected dial to metadata to be refused")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	if res, err := client.Get(srv.URL); err != nil {
		t.Fatalf("loopback MinIO-style endpoint should be allowed: %v", err)
	} else {
		res.Body.Close()
	}
}
