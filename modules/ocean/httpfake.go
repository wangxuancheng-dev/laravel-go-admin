package ocean

import (
	"net/http"
	"testing"
	"time"

	oceanplugin "plugins/ocean"
)

// OceanHTTPFake is satisfied by httpclienttest.Fake.
type OceanHTTPFake interface {
	Transport(next http.RoundTripper) http.RoundTripper
}

// UseOceanHTTPFake routes the Ocean client's stdlib HTTP through fake so tests
// can use httpclienttest.Respond.
func UseOceanHTTPFake(t testing.TB, fake OceanHTTPFake) {
	t.Helper()
	oceanplugin.SetHTTPClient(&http.Client{
		Transport: fake.Transport(http.DefaultTransport),
		Timeout:   20 * time.Second,
	})
	t.Cleanup(func() { oceanplugin.SetHTTPClient(nil) })
}
