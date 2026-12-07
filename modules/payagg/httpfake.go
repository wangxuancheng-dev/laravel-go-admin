package payagg

import (
	"net/http"
	"testing"
	"time"

	"plugins/payagg/ocean"
)

// OceanHTTPFake is satisfied by httpclienttest.Fake.
type OceanHTTPFake interface {
	Transport(next http.RoundTripper) http.RoundTripper
}

// UseOceanHTTPFake routes the portable Ocean client's stdlib HTTP through fake
// so this module's tests can use httpclienttest.Respond.
func UseOceanHTTPFake(t testing.TB, fake OceanHTTPFake) {
	t.Helper()
	ocean.SetHTTPClient(&http.Client{
		Transport: fake.Transport(http.DefaultTransport),
		Timeout:   20 * time.Second,
	})
	t.Cleanup(func() { ocean.SetHTTPClient(nil) })
}
